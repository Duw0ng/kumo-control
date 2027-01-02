# Verification report

## v0.2.0-alpha.28 (2027-01-01)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL; frontend tests, typecheck, Prettier, build | PASS |
| Two builds in folders, languages and time zones that differ: every file is the same | PASS |
| Signing script: wrong fingerprint, wrong passphrase, real console without showing it; Kumo accepts the signature | PASS |
| Launcher in Linux, everything killed at each change on the disk, with a good version and a broken one: program and database always belong together | PASS |
| Server, power cut at 15 moments of an update, four of them with a broken version, and trying again | PASS |
| Changes while Kumo is updated: waited for before, or refused | PASS |
| Downloads and redirects outside GitHub refused | PASS |
| More moments of a cut while a server goes back | PENDING |
| The launcher in Windows; GitHub, its workflow and the same build there; the exact PostgreSQL image | PENDING |

## v0.2.0-alpha.27 (2027-01-01)

Against a local server that answers like the API of GitHub.

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL; frontend tests, typecheck, Prettier, build | PASS |
| Launcher in Linux: update, launcher replaced, page reloads by itself | PASS |
| Kumo in a second machine updates itself from its container | PASS |
| A version that does not start: the previous one and its data come back, in both | PASS |
| Update cut in the middle: the next start goes back | PASS |
| Without a signature: not offered. Signed by another key, old version renamed, file changed: refused | PASS |
| `scripts/release.sh` builds every file | PASS |
| The launcher updating itself in Windows; GitHub and its workflow | PENDING |

## v0.2.0-alpha.26 (2027-01-01)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL; frontend tests, typecheck, Prettier, build | PASS |
| Installation by SSH in a second machine, from the panel, with quotes and `$` in the password | PASS |
| The installed Kumo manages its own server from its container | PASS |
| Update; update to a version that does not start: previous version and data are back | PASS |
| An older Kumo does not replace a newer one | PASS |
| Back to the computer with the data of the server, to the server again, and without the server | PASS |
| Computer closed in the middle of the installation: the server ends it | PASS |
| Docker restarted: Kumo starts by itself | PASS |
| Domain through a real Caddy, with its own certificate; forged client address ignored; back to private | PASS |
| DNS record created, and an existing one respected, against a fake Cloudflare | PASS |
| The official `postgres:16-alpine` image (the lab uses one of its own with the same behaviour) | PENDING |
| ARM servers; Let's Encrypt; real Cloudflare; firewall of Oracle | PENDING |

## v0.2.0-alpha.25 (2027-01-01)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| PostgreSQL 16 and MariaDB 10.11: create, enter with the new user, change its password; taken names and administrators refused | PASS |
| Linux user by real SSH: enters with its key and as administrator; blocked or without the key, does not enter | PASS |
| The user and the key of Kumo cannot be blocked or removed | PASS |
| Real ufw turned on; Kumo enters again | PASS |
| New connections cut on purpose: the firewall turned itself off, and could be turned on later | PASS |
| Certificates of a real Caddy | PASS |
| MySQL 8; certificates of Let's Encrypt; ufw with IPv6 | PENDING |
| Upgrade from v0.2.0-alpha.24, 390 px | PASS |

## v0.2.0-alpha.24 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| Test of real copies of PostgreSQL 16 and 17, MariaDB 10.11 and Redis 7; nothing left behind | PASS |
| The same copies, damaged: told as not restorable | PASS |
| Image that does not start like the official ones: “could not be tested”, without an alert | PASS |
| Telegram with a simulated bot: wrong token, nobody wrote, connect, send | PASS |
| Change of the master key: wrong old key changes nothing; right one passes all; old copies open; later without the old key | PASS |
| Real Telegram; MySQL 8; Valkey | PENDING |
| Upgrade from v0.2.0-alpha.23, 390 px | PASS |

## v0.2.0-alpha.23 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| Task made in the panel and run by the real cron; output, exit code, alert | PASS |
| Edit, pause, resume and delete without touching the other lines of the crontab | PASS |
| A task that is still running does not start twice; output limited to 60 KB | PASS |
| Project moved between two machines with a Docker each: PostgreSQL with 20,000 rows, two volumes, a built image, files of other owners, links; compared one by one | PASS |
| It does not work there: original running again, nothing left in the other | PASS |
| The other server cuts the connection halfway: same result | PASS |
| Kumo killed halfway: the original started by itself | PASS |
| Image downloaded from a registry by its exact digest; servers with different processors | PENDING |
| systemd timers of a real server | PENDING |
| Upgrade from v0.2.0-alpha.22, 390 px | PASS |

## v0.2.0-alpha.22 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| Signature of requests identical to the one of Oracle's official Python SDK | PASS |
| Connect, open in both, open what was missing, refused permission, close in both, disconnect; real iptables and a simulated Oracle | PASS |
| Port of SSH and rules made by others not closed | PASS |
| Upgrade from v0.2.0-alpha.21, 390 px | PASS |
| Real Oracle Cloud: the policy, the key and a port | PENDING |

## v0.2.0-alpha.21 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| Webhook signatures of GitHub, Gitea and GitLab; wrong, empty, too large and unknown ones refused | PASS (made by the tests) |
| A signed message updates a real project 4 s later | PASS |
| Test copy of a private repository over SSH: own port and image, both running at once | PASS |
| Copy refused with shared network, folders, fixed addresses or Docker's socket, settled by the real Docker Compose | PASS |
| New version tried in the copy and passed to production; the branch reached it later with another history | PASS |
| Real iptables and ufw in a separate network: open, close, ranges, networks, list changed meanwhile | PASS; ufw with IPv6 PENDING |
| Rule of SSH without a way to remove it | PASS |
| Upgrade from v0.2.0-alpha.20, 390 px | PASS |
| Webhook sent by the real GitHub; the firewall of an Oracle server | PENDING |

## v0.2.0-alpha.20 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| Values with quotes, dollars, backslashes and spaces written and read back by the real Docker Compose | PASS |
| Project refused for a missing variable, filled in the panel, applied; the container received the exact value | PASS |
| Profile turned on, applied and turned off | PASS |
| Status of real PostgreSQL 16, MariaDB 10.11 and Redis 7.0 in containers | PASS |
| Network traffic live and in the history | PASS |
| Temperature: reading, alert and its end | PASS with simulated sensors; PENDING on a real computer |
| Upgrade from v0.2.0-alpha.19, 390 px | PASS |
| MySQL 8 | PENDING |

## v0.2.0-alpha.19 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| Request signature equal to the published example of AWS | PASS |
| Bucket on a simulated S3 server that validates signatures (moto): wrong key, sending, download, delete, 75 MiB in three parts | PASS |
| Failed part repeated; a refused one discards what was sent | PASS |
| Second folder: sending, disk not connected, alert, recovery, opening a copy whose first file is lost | PASS |
| Real Redis 7.0 with password and append-only file: copy, erase everything, restore with the command shown, restart | PASS |
| Damaged or incomplete Redis files refused | PASS |
| Services over real SSH and sudo with a simulated systemd: actions, failure, slow action, protected services | PASS |
| Upgrade from v0.2.0-alpha.18, 390 px | PASS |
| Real R2, B2 or AWS; a real systemd; Valkey | PENDING |

## v0.2.0-alpha.18 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| Steps of the CI workflow in a clean copy (not on GitHub; without its SSH fixture script) | PASS |
| Thirteen Compose files of the catalog accepted by `docker compose config` | PASS |
| PostgreSQL installed from the catalog on a real host, healthy (image built in the lab) | PASS |
| Images of the catalog downloaded from their registries | PENDING (the lab cannot reach them) |
| Renewal: suggestion, alert, renew, edit, remove, 390 px | PASS |
| Expiry date from a registry | PASS with a simulated registry; PENDING with a real one |
| Messages silenced and summarized, simulated Discord | PASS |
| Installation with `docker compose`: healthy, data and session kept after recreating it | PASS with lab images; PENDING with the real `Dockerfile` |
| 100 simultaneous clients for 10 s: 16490 answers without errors, 99 % under 151 ms, 15 MB of memory | PASS |
| PostgreSQL stopped: 503 at once, recovers by itself in 1 s | PASS |
| Clean stop in 0.5 s; sixth wrong password refused | PASS |
| Stop plan cancelled halfway: the current container finishes, the database is not touched | PASS |
| Side menu on a 700 px high screen | PASS |
| Repeated from earlier versions: import, publish and join the proxy, folder copies, versions, private Git, accounts | PASS |

## v0.2.0-alpha.17 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Fifty frontend tests, typecheck, Prettier, build; npm audit without findings | PASS |
| Every route tried without a session and with none, view, operate and manage, on its server and on another | PASS |
| A server without permission answers the same as one that does not exist | PASS |
| Open terminal closed 0.3 s after removing the permission | PASS |
| Blocked, deleted and reset accounts lose their sessions | PASS |
| Second factor: RFC 6238 vectors, wrong, repeated and expired codes, recovery codes used once | PASS |
| Session kept after restarting Kumo; ended by changing the owner's password | PASS |
| Upgrade from v0.2.0-alpha.16, 390 px | PASS |
| QR code read by an image decoder | PASS |
| QR code read by a real phone | PENDING |

## v0.2.0-alpha.16 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Fifty frontend tests, typecheck, Prettier, build | PASS |
| Real host, private repository over SSH: refused without its key, cloned with it | PASS |
| Update, switch branch and back, return to an earlier commit | PASS |
| New version that fails its health check: the previous one runs again | PASS |
| New version that asks for privileged mode: downloaded, not started | PASS |
| Automatic update applied; a broken one goes back, raises one alert and is not repeated; the next good one closes it | PASS |
| Files changed by hand on the server are never overwritten | PASS (automated test with real Git) |
| Remove container, image, volume, network; create; connect; pause; audit CSV; 390 px | PASS |
| Upgrade from v0.2.0-alpha.15 | PASS |
| A private repository on GitHub or GitLab | PENDING (the lab has no access to them) |
| Alert delivered to Discord | PENDING |

## v0.2.0-alpha.15 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Forty-seven frontend tests, typecheck, Prettier, build | PASS |
| Real host: folders of a running container with a file that keeps growing | PASS |
| Real host: restored next to the originals, identical in content, owner, permissions and links | PASS |
| Real host: restored over damaged files with the container stopped; refused while it runs | PASS |
| Archive cut at any point, or without its closing blocks, is discarded | PASS |
| Paths longer than the old tar format allows | PASS (it first closed Kumo; fixed and covered by a test) |
| 1.5 GB copied and verified in 14 seconds on the lab, with 23 MB of memory | PASS |
| Cancel leaves no file; low disk stops the copy | PASS |
| Daily copy, remembered folders, plan removed, 390 px | PASS |
| Upgrade from v0.2.0-alpha.14 | PASS |
| A real Crafty installation and a real game world | PENDING |
| Free disk measured on Windows | PENDING (built, not run) |

## v0.2.0-alpha.14 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Forty-five frontend tests, typecheck, Prettier, build | PASS |
| Real host, proxy in a container and the port blocked: 502, connected to its network, 200 | PASS |
| The existing site of the same proxy keeps answering | PASS |
| Project with one service recreated and another not; override deleted again | PASS |
| Service names repeated between networks refused | PASS |
| First DNS server blocked: the next one answers | PASS |

## v0.2.0-alpha.13 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Frontend tests, typecheck, Prettier, build | PASS |
| Token forms, Global API Key, pasted command, and the reason from Cloudflare | PASS against a local stand-in |
| Cloudflare with a real account | PENDING |

## v0.2.0-alpha.12 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Forty-five frontend tests, typecheck, Prettier, build | PASS |
| Real host, Caddy in a container: publish, shared network, HTTPS program, remove; the file ends identical | PASS |
| Real host, Caddy installed on the system, with sudo | PASS |
| Real host, nginx installed on the system: publish, keep the existing site, remove | PASS |
| Real host, no proxy: install Kumo's own from the panel and publish | PASS |
| A name already configured is refused; a rejected configuration is put back unchanged | PASS |
| Without sudo, with a broken nginx configuration or without a mounted Caddyfile: refused with the reason | PASS |
| A port that only listens on 127.0.0.1 is reported when the proxy is a container | PASS |
| certbot: its command, a missing account and a failure | PASS with a stand-in for certbot |
| Public certificates from Let's Encrypt | PENDING (the lab has no public address; its own authority was used) |
| Cloudflare: pagination, wrong token, invalid or changed record, refusal | PASS against a local stand-in |
| Cloudflare with a real account | PENDING |
| Versions: apply twice, compare, go back including `.env`, apply again | PASS |
| Browser: publish, DNS, versions, 390 px; import again as in alpha.11 | PASS |
| Upgrade from v0.2.0-alpha.11 | PASS |

## v0.2.0-alpha.11 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Forty-one frontend tests, typecheck, Prettier, build | PASS |
| Archives with absolute, parent or Windows paths, links, cut or empty | PASS (refused or left out) |
| A failed clone or upload leaves no project folder | PASS |
| Real host: ZIP without Compose files, built and run | PASS |
| Real host: `docker run` conversion and its warnings | PASS |
| Real host: clone from GitHub, unknown repository, update, rebuild, remove and run again | PASS |
| Name of an existing folder or running project refused | PASS |
| Generated Dockerfiles for Node.js, Python, Go and PHP | PENDING (no access to their base images) |
| Price lists: parsers against the formats and values of the real services | PASS |
| A source that fails keeps its earlier data and date | PASS |
| Price lists and registries downloaded by Kumo itself | PENDING (no access from the lab) |
| Planner: first price, renewal, growth, tax, currency, missing rate | PASS |
| Browser: import, market, comparison, planner saved, 390 px | PASS |
| Upgrade from v0.2.0-alpha.10 | PASS |

## v0.2.0-alpha.10 (2026-12-31)

This version was tested on a disposable Linux host with OpenSSH, Docker Engine 29.10
and Docker Compose 5.8, as an ordinary user in the docker group.

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Thirty-three frontend tests, typecheck, Prettier, build | PASS |
| Paths and names from labels cannot add commands or options | PASS |
| An answer Kumo does not understand is an error, never "no changes" | PASS |
| Real Compose: only the edited service is recreated, the database keeps its ID | PASS |
| Real Compose: invalid file, undefined variable, file edited after the review | PASS (nothing applied) |
| Real Compose: protected database recreated with its 50,000 rows | PASS |
| Real Compose: a container that keeps failing is reported | PASS |
| SSH cut in the middle: Compose finishes, Kumo reports an unknown result | PASS |
| Failed image download leaves the containers alone | PASS |
| Real host, features of alpha.7 to alpha.9: files, copy and restore, system, Docker resources, live logs | PASS |
| Successful image download from a registry | PENDING (no registry access in the lab) |
| Older Compose versions; the maintainer's server | PENDING |

## v0.2.0-alpha.9, including alpha.8 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Thirty-three frontend tests, typecheck, Prettier, build | PASS |
| A dump cut short or ended with an error is discarded, never listed as good | PASS |
| Altered, cut or reordered encrypted files and a wrong key are refused | PASS |
| Plans keep the newest copies, manual ones stay, one alert per failure | PASS |
| PostgreSQL 16 restored with the shown command: empty server and over a damaged one | PASS (200,000 rows identical, roles, views, functions, sequences) |
| MariaDB 10.11 restored with the shown command: same two cases | PASS (50,000 rows identical, users, triggers, procedures) |
| `decrypt-backup` with only the master key | PASS |
| Export and import: permissions start off, existing servers untouched | PASS |
| System: parsers, and the command in a shell without the tools | PASS |
| Browser: both pages, wrong password, failure and alert, 390 px | PASS (simulated host) |
| Upgrade from v0.2.0-alpha.7 | PASS |
| MySQL (the Oracle one), `docker compose` installation | PENDING |
| Real host | PENDING |

## v0.2.0-alpha.7, including alpha.6 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Twenty-nine frontend tests, typecheck, Prettier, build | PASS |
| Alert thresholds, hysteresis, one notification per change | PASS |
| History, alerts, checks and settings (PostgreSQL) | PASS |
| Webhook: only Discord addresses, encrypted, never returned or audited | PASS |
| Files: in-place save, conflict, failed upload leaves nothing, no replacing by accident | PASS (real SFTP client and server) |
| Files: permission, Origin, sensitive names, downloads never rendered, audit without content | PASS |
| Browser: real samples, charts, table, web alert, edit, conflict, CRLF, 40 MB upload, download, 390 px | PASS (simulated host) |
| Upgrade from v0.2.0-alpha.5 | PASS |
| Delivery to the real Discord service | PENDING |
| Real host | PENDING |

## v0.2.0-alpha.5 (2026-12-31)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Twenty-six frontend tests, typecheck, Prettier, build | PASS |
| Dependency order, cycles, setup tasks and one-off containers | PASS |
| A failed, cancelled or unhealthy step prevents the following ones | PASS |
| No other action, unlink or permission change between two steps (PostgreSQL) | PASS |
| Interrupted project action is reconciled and never replayed (PostgreSQL) | PASS |
| Retention keeps recent and active jobs (PostgreSQL) | PASS |
| Browser: plan, stop, start with health wait, failure, cancel, 390 px | PASS (simulated host) |
| Browser: images, volumes, measured sizes, networks | PASS (simulated host) |
| Upgrade from v0.2.0-alpha.4 | PASS |
| Real host | PENDING |

## v0.2.0-alpha.4 (2026-12-30)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Twenty-three frontend tests, typecheck, Prettier, build | PASS |
| Live views reject a foreign or missing Origin, no session and bad IDs | PASS |
| Live views end on logout and controller shutdown; limit enforced | PASS |
| CPU from two samples, counter reset after a restart, cache left out | PASS |
| Logs continue after stop and start without repeated lines | PASS |
| Browser: usage, totals, pause, filter, scroll, 390 px, dropped host | PASS (simulated host) |
| Upgrade from v0.2.0-alpha.3 | PASS |
| Real host | PENDING |

## v0.2.0-alpha.3 (2026-12-30)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Eighteen frontend tests, typecheck, Prettier, build | PASS |
| Protected container without, or with a partial, name | REJECTED before contacting Docker's stop |
| Same action sent straight to the API without the name | REJECTED by the worker |
| Protection storage failure blocks the action | PASS |
| Browser: protect, unprotect, project review, larger terminal | PASS (simulated host) |
| Browser: terminal in a tab, reload warning, logout closes it, 390 px | PASS (simulated host) |
| Upgrade from v0.2.0-alpha.2 | PASS |
| Real host: a protected container asks for its name, reported with a screenshot | PASS |

## v0.2.0-alpha.2 (2026-12-30)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Fifteen frontend tests, typecheck, Prettier, build | PASS |
| Foreign or missing Origin, no session, permission off, injected container ID | REJECTED before contacting the host |
| Granting without or with a wrong password; guessing is rate limited | REJECTED |
| Revoke, logout, shutdown and idle close the terminal with a reason | PASS |
| Typed content absent from the audit log | PASS |
| Browser: UTF-8, paste, Ctrl+C, Tab, exit, reconnect, container shell, 390 px | PASS (simulated SSH host, real shell) |
| Upgrade from v0.2.0-alpha.1 leaves the terminal disabled | PASS |
| Real host: shell inside a container, reported with a screenshot | PASS |
| Real host: server shell | PENDING |

## v0.2.0-alpha.1 (2026-12-30)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL | PASS |
| Thirteen frontend tests, typecheck, Prettier, build | PASS |
| Details endpoint sends only GET and leaks no planted secret | PASS |
| Upgrade of a v0.1.3 database; grouping, details and stop in the UI | PASS (simulated host) |
| Real Docker host: grouping and details, reported with screenshots | PASS |

# v0.1.3 development preview

Date: 2026-12-30. Go 1.27.5, Node 22, PostgreSQL 16, Chromium.

## Executed

| Check | Result |
|---|---|
| gofmt, go vet, go mod tidy -diff | PASS |
| go test -race, including PostgreSQL integration | PASS |
| Coverage: jobs 98%, store 69%, httpapi 68%, remote 60%, security 59%; total 64% | MEASURED |
| Ten frontend tests, typecheck, Prettier and production build | PASS |
| Upgrade of a v0.1.2 database with linked servers | PASS |
| 200 anonymous logouts add no audit rows | PASS |
| Forced stop, clean stop, restart and Docker refusal in the UI | PASS (simulated host) |
| Docker socket without permission | PASS (simulated host) |
| Database restart regains the lease; a second controller refuses to start | PASS |
| 390 px viewport without horizontal overflow | PASS |

The simulated host is a local SSH server with a fake Docker API.

## Observed on a real server

Reported by the maintainer with screenshots, Ubuntu 20.04 and Docker 28.2.0-rc.1:
SSH registration, metrics, inventory, logs, and stop/start of a disposable
container. On v0.1.3: stop, start and restart of a disposable nginx container,
the missing StopTimeout warning, and the local Windows launcher.

## Pending

| Check | Reason |
|---|---|
| docker compose installation | No Docker daemon available here |
| GitHub Actions run | Repository not published |
| pgx v5.7.6 and x/crypto v0.43.0 checksums against sum.golang.org | Network not available here; computed from the official GitHub tags. The other go.sum entries match checksums published by upstream modules |
| Full accessibility review | Not started |

## v0.2.0-alpha.29 (2027-01-01)

Second external review. Its four findings about recovery were confirmed in the code and fixed.

| Check | Result |
|---|---|
| Recovery script with a simulated Docker: 14 cases, among them a question that fails, a missing copy and a name that does not change | PASS, in `go test` |
| Server with real Docker and PostgreSQL: good update, broken update | PASS |
| 7 power cuts in the server, finished by `recover.sh` alone, run by hand as cron would | PASS |
| Second installation while another holds the lock | Refused |
| Launcher on Linux killed at every change of the disk: good version 10 points, broken version 12 points | PASS |
| Second launcher, unreadable `estado.json`, missing previous version, number of PostgreSQL reused by another program | PASS |
| PostgreSQL alive that does not answer in its port | The launcher stops and keeps its lock |
| `go vet`, `go test ./...`, types and tests of the panel | PASS |
| The launcher in Windows, cron itself starting `recover.sh`, GitHub, the exact image of PostgreSQL | NOT RUN |
| `go test -race`, installing in a clean server through the domain | NOT RUN in this version |

## v0.2.0-alpha.30 (2027-01-01)

| Check | Result |
|---|---|
| `go vet`, `go test -race ./...` with PostgreSQL, types and 63 tests of the panel | PASS |
| Server with real Docker and PostgreSQL: good and broken update; the new version starts on trial and is confirmed after | PASS |
| 5 power cuts in the server, finished by `recover.sh` run by hand | PASS |
| Launcher on Linux, through the signed update: killed at 5 points with a good version and at 7 with a broken one; trial and confirmation seen in the log | PASS |
| Version taken back, or changed, between the download and the installation | Refused, in `go test` |
| Signer: another version, changed file, missing file, no commit, another fingerprint, another public key | Refused; the good one is signed |
| Build from a clean clone, with its commit, and the checks of files of the workflow run by hand | PASS |
| Windows, GitHub and its workflow, cron itself, the exact image of PostgreSQL | NOT RUN |

## v0.2.0-alpha.31 (2027-01-01)

| Check | Result |
|---|---|
| `go vet`, `go test -race ./...` with PostgreSQL, types and tests of the panel, format | PASS |
| The key in the program is 32 bytes long and is the one used when nothing else is set | PASS, in `go test` |
| Two builds from two clean clones, one with a clean installation of the packages | The same files |
| A version signed with the real key, GitHub and its workflow, an update from the public page | NOT RUN |

## After publishing v0.2.0-alpha.31, and v0.2.0-alpha.32 (2027-01-01)

| Check | Result |
|---|---|
| CI on GitHub: tests with PostgreSQL 16.16, a real SSH server and container, the `Dockerfile` and the installation with Compose | PASS |
| The build of GitHub and the one of the maintainer for alpha.31 | The same fingerprint |
| alpha.31 signed, published, found and downloaded from GitHub by the code that Kumo uses, all its files | PASS |
| alpha.32: `go vet`, `go test -race ./...`, types, format, 63 tests of the panel | PASS |
| An update from the panel in Windows | NOT RUN |

## v0.2.0-alpha.33 (2027-01-01)

| Check | Result |
|---|---|
| The first update from the panel in a real Windows, alpha.31 to alpha.32, from GitHub | PASS, by the maintainer |
| 60 applications of the catalog installed on GitHub with their defaults: they answer, stay up 20 seconds and have an image for ARM | PASS. Not checked: using each one, its HTTPS, or running it on ARM |
| `go vet`, `go test -race ./...` with PostgreSQL, types, format, 65 tests of the panel | PASS |
| Search and groups of the catalog in a browser, also at 390 pixels | PASS |
| Folders to upload files, in a real server over SSH | PASS: they belong to the user |

## v0.2.0-alpha.34 (2027-01-01)

| Check | Result |
|---|---|
| A project of the catalog published with a domain in the server of the maintainer | PASS, by the maintainer; it needed the button for the proxy |
| Kumo in a real server over SSH, behind a Caddy in a container: private, domain, again, and back to private. HTTPS answers, the page that was there stays, the data stays | PASS, with a local certificate |
| The same with a service called `db` in the network of the proxy | PASS |
| Domain with the second factor only in the Kumo of the computer, or in none | Refused |
| An update taken back keeps the network that its version had | PASS, in `go test` with a simulated Docker |
| Publishing a project that only listens in 127.0.0.1, in a browser | PASS, until the page answers |
| `go vet`, `go test -race ./...`, types, format, 65 tests of the panel | PASS |
| A domain of Let's Encrypt for Kumo itself | NOT RUN |

## v0.2.0-alpha.35 (2027-01-01)

| Check | Result |
|---|---|
| Kumo moved to a domain with Let's Encrypt, in the server of the maintainer, with alpha.34 | PASS, by the maintainer; HTTPS failed in the first minutes, which this version corrects |
| One project with four names of three domains, in a browser, through a real Caddy | PASS, with a local certificate and a simulated Cloudflare: two show the page, two lead to it with the path |
| The block that leads to another name, in a real nginx | PASS, without its certificate |
| The new order, DNS before the proxy, with a real Cloudflare | NOT RUN |
| 50 servers watched at once over SSH (one machine with 50 addresses) | PASS: 29 MB of memory and 0.3 % of a processor for Kumo |
| The same with 756,000 samples, a week of each: history of 7 days, 20 requests at once | PASS: half in less than 0.22 s |
| `go vet`, `go test -race ./...`, types, format, 66 tests of the panel | PASS |

## v0.2.0-alpha.36 (2027-01-01)

| Check | Result |
|---|---|
| In a real server over SSH, from a browser: import a ZIP, update it with another, and go back | PASS: the `.env` and the volume stay, the file that the new one does not have leaves and returns |
| A version whose program ends with an error | PASS: the previous one runs again by itself |
| Repeated upload, cut upload, link that leads outside, folder in the place of a file, failure while writing, file edited by hand, Compose with another name | PASS, in `go test` with a real shell |
| A real power cut while the files are written | NOT RUN |
| A server with BusyBox instead of GNU tools | NOT RUN |
| `go vet`, `go test -race ./...`, types, format, 66 tests of the panel | PASS |

## v0.2.0-alpha.37 (2027-01-02)

| Check | Result |
|---|---|
| New Go libraries: hashes, `go vet`, `go test -race ./...` with PostgreSQL | PASS |
| The commands of the README in a clean Linux: installation, signing in, registering a server, deploying a project, `down` and `up` | See **Actions → Install** |
| `Kumo-Control-windows.zip` in a clean Windows: first start, and again after closing the window | See **Actions → Install** |
| Known vulnerabilities in the libraries of Go and of the panel | The first check found two in the SSH library (GO-2026-6354 and GO-2026-6355): a hostile server could leave a connection of Kumo stuck. Corrected with its new version; see **Actions → Vulnerabilities** |
| A session in a browser with these libraries, against a real server over SSH: import, update, failed update and going back | PASS |

## v0.2.0-alpha.38 (2027-01-02)

| Check | Result |
|---|---|
| Every text of the panel, its errors, the catalog and the alerts exists in Japanese | PASS, in the tests |
| The Japanese texts reviewed by a native speaker | PENDING |
| Public demo in a browser, in computer and phone size: every page of its menu, without errors, overflow or requests to a server | PASS |
| `go vet`, `go test -race ./...`, types, format and tests of the panel | PASS |
| Opening Kumo with the port of its database taken, and with Kumo killed and opened again | PASS in Linux; in Windows, see **Actions → Install** |
| The demo published in GitHub Pages | PENDING: Pages has to be turned on in the repository |

## v0.2.0-alpha.39 (2027-01-02)

| Check | Result |
|---|---|
| Mail against a test server: TLS from the start and STARTTLS, both ways to sign in, wrong password, refused recipient, certificate of another name, server without encryption (the password is not sent) | PASS, in `go test` |
| Mail with a real account of a provider | PENDING |
| PostgreSQL in a real server, from a browser: create, refuse while a program is connected, refuse the user that still owns it, delete both | PASS |
| MariaDB: the same orders against a real server of it, by hand | PASS |
| MySQL of Oracle | NOT RUN |

## v0.2.0-alpha.40 (2027-01-02)

| Check | Result |
|---|---|
| gofmt, go vet, go test -race with PostgreSQL; frontend tests, typecheck, Prettier, build | PASS |
| Two folders of a real container copied and put back, apart and over the present files: owners and links kept, in an ordinary container and in a read-only one | PASS |
| A program with its database in a read-only container: copied, brought to another container and working there with its accounts | PASS |
| In a read-only container, the owner of the chosen folder itself stays as it was; its files get theirs back | KNOWN LIMIT |
