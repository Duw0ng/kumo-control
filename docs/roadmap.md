# Roadmap status

State of every stage at v0.2.0-alpha.39, compared with the code. “Done” means it was
tried against a real host; see [verification](verification.md) for each check.

## 0.1 Server & Docker
- **Done:** registration with a pinned identity, durable jobs, protections, live metrics and logs, audit.
- **Done:** installation with `docker compose`, tested on GitHub with the published base images.

## 0.2 Applications
- **Done:** details of containers, images, volumes and networks; create, remove, connect; removal of unused images; pause; import of existing Compose projects; plan, apply, rebuild, take down; earlier versions of the files.
- **Done:** catalog of 60 applications, each one installed by a workflow.
- **Done:** Compose profiles, missing variables filled in the project's `.env`; status, sizes and users of databases; creating databases with their user and changing passwords.
- **Done:** deleting databases and users, one at a time and only when nothing uses them.

## 0.3 Domains & networking
- **Done:** Cloudflare DNS with preview; publishing through Caddy, nginx or Kumo's own proxy with HTTPS and restore on refusal; expiry alert of certificates seen by web checks; open ports.
- **Done:** certificate shown for each site of a server.
- **Missing:** internationalized names; other DNS providers; fallback servers and balancing.

## 0.4 Marketplace
- **Done:** comparison of domains and VPS with live prices and sources, planner.
- **Left out on purpose:** buying, renewing and paying from Kumo. It links to each provider.
- **Done:** list of owned domains, servers and services with costs, renewal dates and alerts.

## 0.5 Git deployment
- **Done:** public and private repositories with one read-only key each, branches, history, health check, return to the previous version, optional automatic updates, webhooks of GitHub, GitLab and Gitea; test copies and passing their version to production.
- **Missing:** secrets apart from `.env`; isolated builds (they run on the server's own Docker).

## 0.6 Host operations
- **Done:** terminal, files, view of processes, ports and updates; services with their log, start, stop, restart and start with the server.
- **Done:** ports of ufw and iptables, and of Oracle Cloud: see, open, close.
- **Done:** scheduled tasks with their history and alerts.
- **Done:** Linux users and their SSH keys; turning ufw on with a way back.
- **Missing:** changing systemd timers; firewalld.

## 0.7 Databases, backups and monitoring
- **Done:** copies of PostgreSQL, MySQL, MariaDB and Redis and of folders, daily, encrypted and verified; a second destination, folder or S3; history with network traffic and temperature, alerts, Discord, Telegram and mail; weekly tests of restoring.
- **Done:** moving a project with its data to another server.

## 0.8 Identity
- **Done:** users with a permission for each server, administrators, second factor, lasting sessions, immediate revocation, audit with names, retention, filter and CSV export; change of the master key.
- **Missing:** OIDC; optional agent.

## 0.9 and 1.0
- **Done:** Kumo in a server from the panel: installation, updates with a way back, copies of itself.
- **Done:** signed updates from GitHub, started by hand.
- **Done:** installation from scratch checked by GitHub in Linux and Windows, weekly check of the libraries, threat model, 50 servers at once, screenshots.
- **Done:** panel and README in Japanese, still without the review of a native speaker; demo ready to publish in GitHub Pages.
- **Done:** frequently asked questions, forms for problems and ideas.
- **Missing:** more project templates. GitHub offers the list of components (SBOM) in Insights → Dependency graph.
