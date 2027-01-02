# ☁ Kumo Control

**A self-hosted control plane for infrastructure you already own.**

Kumo Control connects to existing Linux machines through SSH and gives an operator a
single web workspace for them. No agent and no Docker TCP port are required.

[Español](README.es.md) · [日本語](README.ja.md) · [Architecture](docs/architecture.md) ·
[Security](docs/security.md) · [API](docs/openapi.yaml) · [Changelog](CHANGELOG.md)

> **v0.2.0-alpha.39 — development preview, not production-certified.**
> Automated tests cover the server, PostgreSQL and the browser logic. The installation
> with Docker Compose runs on GitHub on every change. Real-host coverage is partial. See [verification status](docs/verification.md).

![Overview of the demo, with simulated servers](docs/img/overview-en.png)

## What is included

**Servers:** SSH with a pinned ED25519 identity, no agent. Live metrics, history, alerts to
Discord, Telegram and mail, services, scheduled tasks, Linux users and their keys, ufw, iptables and the
firewall of Oracle Cloud, terminal and files.

**Docker:** projects, containers, images, volumes and networks; Compose files with a plan before each
change and earlier versions to go back to; a catalog of 60 applications, each one
installed and checked every month; moving a project with
its data to another server.

**Deployment:** public and private Git repositories, webhooks, automatic updates, health checks and
return to the previous version, test copies that pass to production.

**Domains:** publishing with HTTPS through Caddy, nginx or Kumo's own proxy; Cloudflare DNS;
certificates.

**Data:** encrypted daily copies of PostgreSQL, MySQL, MariaDB, Redis and folders, a second
destination (folder or S3) and weekly tests of restoring; creating and deleting databases and
users.

**Costs:** comparison of servers and domains of many providers with their sources, without buying,
and renewal dates of what you own.

**Panel:** several users with a permission for each server, second factor, audit, English,
Spanish and Japanese, light and dark, mobile, and a demo that contacts no server.

**Kumo itself:** lives in your computer or in one of your servers, copies its own database, and
updates itself with signed versions.

**Not implemented yet:** sign-in with Google or GitHub, other DNS providers, SSH keys
with a passphrase, rootless Docker. See the [roadmap](docs/roadmap.md).

**Start here:** [deploying a website](docs/deploy-a-website.md) ·
[frequently asked questions](docs/faq.md).

## Windows, without Docker

Download `Kumo-Control-windows.zip` from the releases, open it in a folder of your own and run
`local/Iniciar Kumo.bat`. It needs [Node.js](https://nodejs.org) and downloads a portable PostgreSQL
the first time. The password is in `.env`, which it creates.

## Quick start

Prerequisites: Git, Docker Engine/Desktop with Compose v2, Python 3, internet access to
download the build dependencies. On Windows, use PowerShell or WSL with Docker Desktop
running; Python may be invoked as `py -3` instead of `python3`.

```bash
git clone https://github.com/Duw0ng/kumo-control.git
cd kumo-control
python3 scripts/init_env.py
docker compose up -d --build
docker compose logs -f kumo
```

Open **http://localhost:8080** (use this exact hostname), sign in with
`KUMO_ADMIN_PASSWORD` from `.env`, or select **Explore interactive demo**.
The demo data lives in browser memory, is explicitly marked as simulated, and
never sends requests to register, monitor or control servers. It resets on exit.

The container listens on 8080; Compose publishes **127.0.0.1:8080 only**.
PostgreSQL is not exposed. For remote access, put the application behind your own
HTTPS reverse proxy or secure tunnel, and set `KUMO_PUBLIC_ORIGIN` to the exact
HTTPS origin (no trailing slash). Restart the service after configuration changes.
Do not publish raw plaintext HTTP. The app itself does not yet provision TLS.

## Register a real Linux server

1. Start on a disposable machine or an authorized noncritical server. Create a
   dedicated SSH identity on a trusted operator workstation:

   ```bash
   ssh-keygen -t ed25519 -f ./kumo-test-key -C "kumo-test"
   ```

   For this preview leave its passphrase empty and protect the private file.
   Provision the **public key** in the authorized Linux account using your normal
   administrative process. Kumo does not provision users or modify SSH config.
2. From a **trusted console or independent existing connection** on the target,
   read its ED25519 host fingerprint:

   ```bash
   ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
   ```

   Copy the complete `SHA256:…` value, not a fingerprint obtained from an
   unverified network scan. The SSH server must offer its ED25519 host key.
3. In Kumo choose **Connect server**, enter hostname/IP, port, username, pinned
   fingerprint and the private key contents. Leave container control unchecked
   for initial inspection. Kumo verifies the fingerprint before authentication
   and checks Linux with `uname -s`; only then is registration saved.
4. Docker is optional. To see Docker workloads, the account must already have
   access to `/var/run/docker.sock` and OpenSSH must permit local Unix-socket
   forwarding: `AllowStreamLocalForwarding` and also `AllowTcpForwarding` in
   `local` or `yes`, which is the default. If Docker cannot
   be accessed, Linux metrics still work and the UI reports the error. Don't
   expose the Docker daemon via TCP. Rootless/custom sockets are not supported.
5. Explicitly enable control on the intended server and confirm operations.
   Follow the job panel: the browser receives an admission response, not a
   completion guarantee. Kumo leaves Docker's configured stop timeout unchanged.
   If the outcome is uncertain, inspect the container before retrying.

**Important:** membership in the Docker group or access to its socket is
effectively root-equivalent on typical rootful Docker hosts. The UI read-only
setting blocks Kumo's mutation endpoints, but does not reduce the SSH key's
underlying privileges. Use dedicated accounts and trusted networks; see
[security](docs/security.md).

## Always-on Kumo

From **Always-on Kumo**, the Kumo of your computer installs itself in one of your servers and moves
there with all its data. It opens through SSH, with nothing exposed, or with a domain and HTTPS. The
server needs Docker. The folder in `KUMO_SERVER_BUNDLE` must have `kumo-linux-amd64` and
`kumo-linux-arm64`. To recover a copy of Kumo: `kumo import FILE.kumoself`, with the same
`KUMO_MASTER_KEY`.

## Development

Requires Go 1.26+, Node 22.18+, PostgreSQL 16+ and access to dependency registries.

```bash
# Backend (set DATABASE_URL, KUMO_ADMIN_PASSWORD and KUMO_MASTER_KEY first)
go test ./...
go vet ./...
go run ./cmd/kumo
# Separate terminal: set KUMO_PUBLIC_ORIGIN=http://localhost:5173
# on the API process before using Vite (restart backend if necessary).
cd web
npm ci
npm test
npm run build
npm run dev
```

Vite proxies `/api` to `127.0.0.1:8080`. The production Go binary serves
`web/dist` itself. Without a backend, Vite can still run the demo.

`go.sum` and `web/package-lock.json` are committed. Use `go mod verify` and `npm ci`
for reproducible builds.

## Operations

- `docker compose down` stops the local Kumo stack without deleting the volume.
  **Do not use `down -v` unless you intend to destroy Kumo's database.**
- One active container job per server, up to four simultaneous server jobs;
  read-only metrics and logs have separate capacity. Jobs block unlink/permission
  edits on their active server, not other servers. The controller has a 30-minute
  observation deadline; Docker's configured stop timeout is untouched. On
  controller interruption, jobs are never replayed automatically.
- Back up PostgreSQL and the master key independently in a secure location.
  Losing the master key makes stored SSH credentials unrecoverable.
- Unlinking a server removes its local registration and encrypted key; it never
  deletes remote resources. Audit events remain.
- To rotate an SSH host key or SSH credential in v0.1, independently validate
  the new host key, unlink, and register again. Revoke old authorized keys on the
  target separately. Existing sessions are cleared by restarting Kumo.
- Database copies are stored in `KUMO_BACKUP_DIR` (a volume in Compose), encrypted with
  the master key; `docker compose down -v` deletes them too. `kumo decrypt-backup FILE
  OUTPUT` recovers one with only `KUMO_MASTER_KEY`. Keep a downloaded copy elsewhere.
- `KUMO_RESET_2FA=1` turns off the second factor of the owner at start. Remove it afterwards.
- `KUMO_PREVIOUS_MASTER_KEY` holds the old key while changing `KUMO_MASTER_KEY`. See [security](docs/security.md).
- `KUMO_AUDIT_RETENTION_DAYS` (default 365, 0 keeps everything) limits audit events
  and finished jobs. Monitoring samples are kept for 7 days and solved alerts for 90.
- Logs may contain application secrets; access is authenticated and audit
  entries omit the log payload.

## Roadmap

What is done and what is missing, stage by stage: [roadmap status](docs/roadmap.md).
See [architecture](docs/architecture.md) for boundaries and acceptance gates.
Contributions: [CONTRIBUTING](CONTRIBUTING.md). License: Apache-2.0.
Maintainer: Duw0ng.
