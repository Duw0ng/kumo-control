package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	_ "time/tzdata" // neither Windows nor an empty image has the time zones

	"github.com/Duw0ng/kumo-control/internal/backup"
	"github.com/Duw0ng/kumo-control/internal/httpapi"
	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
	"github.com/Duw0ng/kumo-control/internal/update"
)

// restartCode asks the launcher to go on with the version that was downloaded.
const restartCode = 75

func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

// serverSecrets is the .env of a Kumo that continues this one: the same keys,
// because the data is encrypted with them, and a database password of its own.
func serverSecrets(password string) map[string]string {
	raw := make([]byte, 24)
	if _, e := rand.Read(raw); e != nil {
		log.Fatal(e)
	}
	out := map[string]string{"KUMO_ADMIN_PASSWORD": password, "POSTGRES_PASSWORD": hex.EncodeToString(raw)}
	for _, k := range []string{"KUMO_MASTER_KEY", "KUMO_PREVIOUS_MASTER_KEY", "KUMO_AUDIT_RETENTION_DAYS", "KUMO_UPDATE_KEY", "KUMO_UPDATE_REPO", "KUMO_UPDATE_API", "KUMO_DB_IMAGE"} {
		if v := os.Getenv(k); v != "" {
			out[k] = v
		}
	}
	return out
}

func main() {
	if len(os.Args) > 1 {
		os.Exit(command(os.Args[1:]))
	}
	password := os.Getenv("KUMO_ADMIN_PASSWORD")
	if len(password) < 16 || len(password) > 1024 {
		log.Fatal("KUMO_ADMIN_PASSWORD must contain 16–1024 characters")
	}
	vault, e := security.NewVault(os.Getenv("KUMO_MASTER_KEY"))
	if e != nil {
		log.Fatal(e)
	}
	previous := os.Getenv("KUMO_PREVIOUS_MASTER_KEY")
	if previous != "" {
		if vault, e = vault.WithPrevious(previous); e != nil {
			log.Fatal(e)
		}
	}
	days, e := retentionDays(env("KUMO_AUDIT_RETENTION_DAYS", "365"))
	if e != nil {
		log.Fatal(e)
	}
	origin := env("KUMO_PUBLIC_ORIGIN", "http://localhost:8080")
	u, e := url.Parse(origin)
	if e != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http") {
		log.Fatal("KUMO_PUBLIC_ORIGIN must be an exact HTTP(S) origin without trailing slash")
	}
	if u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		log.Fatal("Non-loopback public origins require HTTPS")
	}
	if os.Getenv("DATABASE_URL") == "" {
		log.Fatal("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	db, e := store.Open(ctx, os.Getenv("DATABASE_URL"))
	cancel()
	if errors.Is(e, store.ErrLeaseLost) {
		log.Fatal("Could not become the only controller: close the other Kumo using this database, or check that PostgreSQL is reachable")
	}
	if e != nil {
		log.Fatal("Database initialization failed (check configuration and connectivity)")
	}
	defer db.Close()
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	e = db.RecoverJobs(ctx)
	cancel()
	if e != nil {
		log.Fatal("Could not reconcile interrupted jobs")
	}
	if previous != "" {
		ctx, cancel = context.WithTimeout(context.Background(), 30*time.Second)
		n, e := db.Reseal(ctx, vault.Reseal)
		if e == nil && n > 0 {
			e = db.Audit(ctx, model.Audit{Actor: "system", Action: "master_key.change", Target: strconv.Itoa(n), Result: "ok"})
		}
		cancel()
		if e != nil {
			log.Fatal("The secrets could not be passed to the new master key, and nothing changed. Check both keys")
		}
		if n > 0 {
			log.Printf("%d secrets passed to the new master key. Recovery codes and webhook addresses of Git were renewed", n)
		}
		if left := backup.Sealed(os.Getenv("KUMO_BACKUP_DIR"), vault); left > 0 {
			log.Printf("%d copies still need KUMO_PREVIOUS_MASTER_KEY. Keep it until they are gone", left)
		} else {
			log.Print("Nothing in the folder of copies needs KUMO_PREVIOUS_MASTER_KEY. Remove it, unless copies in a second destination are older")
		}
	}
	if os.Getenv("KUMO_RESET_2FA") == "1" {
		// The way back in for an owner who lost the phone and the codes. Whoever
		// can change this configuration already controls Kumo.
		ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
		if e = db.DisableTOTP(ctx, model.OwnerID); e == nil {
			e = db.Audit(ctx, model.Audit{Actor: "system", Action: "account.totp_off", Target: model.OwnerName, Result: "ok"})
		}
		cancel()
		if e != nil {
			log.Fatal("Could not turn off the owner's second factor")
		}
		log.Print("The owner's second factor is off. Remove KUMO_RESET_2FA from the configuration now")
	}
	var proxies []netip.Prefix
	if raw := os.Getenv("KUMO_TRUSTED_PROXY_CIDRS"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(part))
			if err != nil {
				log.Fatal("Invalid KUMO_TRUSTED_PROXY_CIDRS")
			}
			proxies = append(proxies, prefix.Masked())
		}
	}
	api := httpapi.New(db, remote.SSH{}, vault, password, origin, u.Scheme == "https", proxies...)
	if remote.HostAliases, e = remote.ParseAliases(os.Getenv("KUMO_HOST_ALIASES")); e != nil {
		log.Fatal(e)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	web := env("KUMO_WEB_ROOT", "web/dist")
	mux.Handle("/", httpapi.Static(web))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", httpapi.ContentPolicy(""))
		if u.Scheme == "https" {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		mux.ServeHTTP(w, r)
	})
	addr := env("KUMO_LISTEN", "127.0.0.1:8080")
	if _, _, e = net.SplitHostPort(addr); e != nil {
		log.Fatal("invalid KUMO_LISTEN")
	}
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 35 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024}
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	e = api.UseHome(ctx, httpapi.HomeConfig{Bundle: os.Getenv("KUMO_SERVER_BUNDLE"), Web: web, Data: db, Secrets: serverSecrets(password)})
	cancel()
	if e != nil {
		log.Fatal("Could not read whether another Kumo does the work")
	}
	done, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	source, e := update.NewSource(os.Getenv("KUMO_UPDATE_API"), os.Getenv("KUMO_UPDATE_REPO"), os.Getenv("KUMO_UPDATE_KEY"))
	if e != nil {
		log.Fatal(e)
	}
	var again atomic.Bool // the launcher starts the new version
	updates := httpapi.UpdateConfig{Source: source, Desktop: os.Getenv("KUMO_UPDATE_DIR"), Server: os.Getenv("KUMO_HOME_SERVER"), Restart: func() {
		again.Store(true)
		// What does not end by itself must not leave Kumo half closed.
		time.AfterFunc(3*time.Minute, func() { log.Print("something did not end in time"); os.Exit(restartCode) })
		stop()
	}}
	if updates.Work = filepath.Join(os.Getenv("KUMO_BACKUP_DIR"), ".update"); updates.Desktop != "" {
		updates.Work = filepath.Join(updates.Desktop, ".update") // the same disk: the files are only renamed
	}
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
	e = api.UseUpdates(ctx, updates)
	cancel()
	if e != nil {
		log.Fatal("Could not read how the last update ended")
	}
	go keepRecent(done, db, days)
	watching := make(chan struct{})
	go func() { defer close(watching); api.Monitor(db).Run(done) }()
	updating := make(chan struct{})
	go func() { defer close(updating); api.WatchGit(done) }()
	go api.WatchAssets(done)
	go api.WatchTrial(done)
	go api.WatchHome(done)
	go api.WatchUpdates(done)
	copying := make(chan struct{})
	copies := api.Backups(os.Getenv("KUMO_BACKUP_DIR")) // before the first request
	go func() { defer close(copying); copies.Run(done) }()
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-done.Done()
		api.StopAcceptingJobs()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		server.Shutdown(ctx)
		cancel()
		ctx, cancel = context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if !api.WaitJobs(ctx) {
			log.Print("Active jobs may still be executing remotely; outcomes will be marked uncertain on restart")
		}
	}()
	log.Printf("Kumo Control %s listening on %s", model.Version, addr)
	if e = server.ListenAndServe(); e != nil && !errors.Is(e, http.ErrServerClosed) {
		log.Fatal(e)
	}
	<-drained
	<-watching
	<-copying
	<-updating
	if again.Load() {
		db.Close()
		os.Exit(restartCode)
	}
}
