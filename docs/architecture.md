# Architecture & technical scope

## Product definition / definición del producto

Kumo is a provider-independent, self-hosted control plane, not a hosting provider
and not a mandatory replacement for an existing installation. It manages
explicitly enrolled infrastructure and must be able to represent a feature as
unsupported instead of synthesizing data or installing dependencies.

## v0.1 acceptance contract

| Capability | Implementation / expected behavior |
|---|---|
| Registration | Admin provides host, port, account, ED25519 host SHA256 fingerprint and dedicated private key. Pin verified before credential authentication; Linux checked before persistence. |
| Discovery | Read-only fixed commands; no package installation, Docker creation, service restart or firewall changes. Failed Docker discovery does not invalidate Linux metrics. |
| Metrics | Linux CPU sampled over ~300 ms, logical cores, MemAvailable-based memory, root filesystem from df, uptime. Missing values are null (not invented); no history or background polling. |
| Docker | Inventory all containers via version-negotiated Unix-socket HTTP API over SSH. Default socket only. |
| Actions | Start, stop, restart, unpause exact 64-character ID. Admin session + per-server control flag + confirmation + atomic PostgreSQL job/audit. One active job per server; up to four concurrent server jobs, no Docker stop timeout override. Browser disconnect does not cancel accepted actions; verify actual state before success. |
| Logs | Last 200 lines, max 1 MiB, one-shot retrieval; Docker multiplexed and TTY modes supported. Live following since v0.2.0-alpha.4. |
| UI | Server cards, selected-server summary, filtering, audit events, responsive layout, light/dark, EN/ES. Demo isolated in browser memory; never reaches provisioning APIs. |
| Persistence | PostgreSQL registration, encrypted keys, permissions and audit. No password-based SSH, host-key rotation UI, or remote retention policy. |
| Deployment | Compose stack loopback only, one backend instance, non-root container, private database. |

Acceptance requires a passing backend build, frontend build, CI fixture, and a
manual review of the live and demo UI. These gates are defined but not yet all
executed; see verification.md.

## v0.1 logical architecture

```mermaid
flowchart LR
 UI["React / TypeScript<br/>operator browser"] -->|"same-origin REST + session cookie"| API["Go HTTP API"]
 UI -->|"demo only"| Demo["Isolated in-memory demo"]
 API --> Auth["Session + permissions"]
 API --> Store["Repository interfaces"]
 Store --> PG[("PostgreSQL")]
 API --> Vault["AES-256-GCM vault"]
 API --> Remote["SSH Manager"]
 Remote -->|"ED25519 pinned SSH"| Host["Existing Linux host"]
 Host --> Metrics["Fixed /proc + df commands"]
 Host -->|"Unix socket forwarding"| Docker["Docker Engine API"]
 API --> Jobs["Durable jobs / per-server admission"]
 Jobs --> Remote
 Jobs --> Store
 API --> Audit["Audit requested / outcome"]
 Audit --> Store
```

No backend-to-provider requests occur in v0.1. The browser never sees stored
private keys and never connects directly to a remote host. Only the initial
registration request carries a private key over the trusted local/HTTPS link.
SSH access is per operation; no agent, persistent session or access to a local
Docker socket on the controller is required.

### Repository layout

```text
cmd/kumo/            Composition root, configuration, HTTP serving
internal/model/      Domain/read models, registration and audit contracts
internal/security/   Encryption and random identifiers
internal/store/      Store interface, PostgreSQL implementation and numbered migrations
internal/remote/     Remote manager interface, SSH, metrics and Docker adapter
internal/httpapi/    HTTP handlers, auth, input validation, control policy
internal/jobs/       Durable action state machine, execution and reconciliation
web/                React/TypeScript/Vite application
docs/               Architecture, security model, OpenAPI and verification
scripts/            Local secret bootstrap and disposable CI SSH fixture
.github/workflows/  CI checks and Compose smoke build
```

## Technology decisions (ADR summary)

**ADR-001: Modular monolith, not microservices.** Go supports low overhead and
concurrent I/O. Separate packages/interfaces keep remote connections, HTTP,
persistence and security testable. Split independently failing workloads only
when operational evidence demands it.

**ADR-002: PostgreSQL.** Strong transactional persistence and a clear migration
path for users, roles, jobs, audit, catalog and provider credentials. Initial
schema initialization uses numbered, transactional migrations. Migration 2 adds durable jobs; migration 3 adds observed names, default-stop consent, diagnostics and audit source IP. A held advisory lock limits a database to one controller instance.

**ADR-003: No remote agent initially.** Standard SSH + pinned host identity
supports machines already in service. Use direct-streamlocal forwarding into
Docker Engine API instead of exposing Docker on TCP or constructing shell
commands. Metrics use fixed commands; no arbitrary remote shell API.

**ADR-004: REST first.** Go net/http handles REST without a framework. Metrics
and log snapshots are requested on demand. WebSocket events are deferred until
we introduce subscriptions with scoped authorization, origin validation,
backpressure and connection quotas. This avoids claiming an unimplemented
real-time feature or leaking persistent sessions.

**ADR-005: Secrets and initial auth.** One admin bootstrap password from environment,
random 8-hour session tokens hashed in memory, per-IP progressive login throttling, access auditing, strict same-origin mutating
requests, and AES-GCM with independent master key. PostgreSQL stores ciphertext;
AAD binds keys to the registration ID. Multi-user OAuth/OIDC, MFA, fine-grained
ACLs and master-key rotation are release gates before production/multi-tenant use.

**ADR-006: React/TypeScript/Vite.** Single-page app with strongly typed models,
a reusable visual language and EN/ES/JA dictionary. Prefer accessible controls and
semantic HTML. The mode demo is a pure client service, not fake production data.

**ADR-007: Compose for distribution.** Build with separate frontend/backend
stages; run the controller non-root with no Linux capabilities and read-only
filesystem. Keep the database on an internal network. No auto-publication.

**ADR-008: Apache-2.0.** Permissive, explicit patent grant, preserves notices,
welcomes commercial adoption and external contributions.

**ADR-009: Separate liveness from readiness (v0.1.2).** Liveness only checks whether the controller serves HTTP; readiness requires a responding PostgreSQL connection. A database outage does not mean the process must be restarted. A ready response does not certify the state of each remote server.

## Target architecture for v1.0

```mermaid
flowchart TB
 Browser["Browser"] --> Edge["HTTPS edge / reverse proxy"]
 Edge --> API["REST API + WebSocket gateway"]
 API --> Identity["Identity, RBAC, policy"]
 API --> Inventory["Inventory and capabilities"]
 API --> Jobs["Durable jobs + approvals"]
 API --> Vault["Secrets & rotation"]
 API --> Audit["Audit / outbox"]
 Jobs --> Worker["Bounded worker pool"]
 Worker --> Transport["Transport adapters"]
 Transport --> SSH["Pinned SSH"]
 Transport --> Agent["Optional mTLS agent"]
 SSH --> Nodes["Linux / Docker / services"]
 Agent --> Nodes
 Worker --> Provider["Provider adapters"]
 Provider --> Domain["Registrars / DNS"]
 Provider --> Cloud["VPS / cloud APIs"]
 Worker --> Deploy["Git / application deployment"]
 Worker --> Network["Caddy / Nginx configuration adapters"]
 API --> Data[("PostgreSQL")]
 Jobs --> Data
 Audit --> Data
 Nodes --> Telemetry["Scoped telemetry / logs"]
 Telemetry --> Data
 Telemetry --> API
```

### Module boundaries and planned data models

| Module | Responsibility | Initial/planned persistence |
|---|---|---|
| Identity & policy | Authentication, sessions, users, roles, scoped grants, step-up approval | users, memberships, roles, grants, sessions |
| Inventory | Hosts, identity, capabilities, discovery revisions, health | servers (actual), capabilities, discovery_runs |
| Secrets | Key references, encrypted data, versioning, provider tokens | encrypted_key (actual), secret_versions |
| Transport | SSH and opt-in agent behind remote interfaces; deadlines/cancellation | agents, enrollment_tokens |
| Workloads | Docker/Compose, applications, DB instances, systemd, processes | workload inventory, application specs |
| Jobs | Job state, idempotency, cancellation, retries, approval and reconciliation | container_jobs (actual), job_steps, approvals, outbox |
| Monitoring | Bounded polling, sampled series, health and alert evaluation | metric_samples, alerts, incidents |
| Domain/Networking | Domain lifecycle, DNS changes, cert renewal, proxy topology | domains, dns_zones, records, certs, routes |
| Cloud marketplace | Quotes, region/plans, provisioning/import/provider account | providers, offers, quotes, orders, instances |
| Deployment | Git checkout, build plans, versions, rollback | repositories, deployments, releases |
| Backup | Plans, snapshots, verification and restores | backup_plans, backups, restore_jobs |
| Audit | Action intent, actor, resource, outcome, correlation ID | audit_events (actual), retention/export |

### Provider contract (planned)

Each adapter exposes only supported capabilities: discover/import, list
regions/plans, quote, create/renew, inspect and cancel. Domain and VPS
purchases use a server-generated expiring quote with currency, taxes/fees if
available, renewal terms and exact provider identity. Approval is a separate
step; provider calls may run only after explicit operator confirmation and
revalidation. Store no payment card data; redirect to provider checkout where
required. No blanket provider assumptions. Idempotency and reconciliation are
mandatory to prevent duplicate orders after timeout.

### Remote capability and action safety (planned)

A remote capability report records OS, installed service versions, access level,
socket path and supported operations. Modules must degrade gracefully when
capabilities are absent. SSH uses known fingerprints; future opt-in agent runs
outbound mTLS with unique identity, enroll/revoke flow and bounded task protocol.
No automatic remote installation; setup requires operator authorization.

Every state change becomes a durable job with a resource lock, exact payload,
confirmation where required and actor context. Failed operations with uncertain
outcomes must inspect current remote state before any retry. Destructive steps
require a preview, impact analysis and strong confirmation. Audit records do not
contain secrets, command output or full credentials.

### Reverse proxy decision (v0.3)

Evaluate Caddy first for managed installations (automatic TLS and reloadable
config), Nginx for servers that already use it and require compatibility.
Detection is passive. Never overwrite existing configurations; propose a diff,
validate syntax, back up original files, require explicit approval, reload
rather than replace when possible, and verify health with rollback. Load
balancing/health fallback belong to the networking module, independent of providers.

### Milestones and release gates

- **v0.1 Server & Docker**: fulfill scope above; resolve lockfiles, run integration
  and smoke tests; add accessibility/keyboard testing before promoting preview.
- **v0.2 Application Manager**: Compose import, container inventory detail, safe
  create/update/restart workflows, application catalog reviewed for supply chain,
  local job persistence, profiles and capability reports.
- **v0.3 Domain & Networking**: import DNS, explicit change previews, proxy adapter
  rollback, certificate observations/renewal and controlled configuration management.
- **v0.4 Cloud Marketplace**: first provider adapter selected by documented API,
  quotes/approvals, cost visibility, import/provision idempotency. Never store cards.
- **v0.5 Git Deployment**: repo integration, isolated build execution, scoped tokens,
  immutable release IDs, health checks and explicit rollback.
- **v1.0**: agent optional, mature RBAC/MFA, persistent jobs and event subscriptions,
  backup/restore tested, incident/alert history, database managers, file transfers,
  process/systemd/cron/firewall modules, threat review, translations and upgrades.

Cross-cutting before stable: benchmarks under fleet load, dependency/SBOM scans,
end-to-end tests with multiple distributions and Docker versions, backup drill,
observability, migration compatibility, release signing, accessible responsive UI
and external security review. The Japanese texts still need the review of a
native speaker; until then the panel and the README say so (ADR-048).

## v0.1.1: container job state machine

- Admission: validate role and confirmation, reserve one of four worker slots,
  lock server row, recheck server control, insert job and requested audit in one
  transaction. Unique partial index enforces one active action per server.
- Worker: queued → running, then credential retrieval and preflight inspect. If
  preflight fails or state changed, record failed without sending a mutation.
- Dispatch: fixed API path, no t query override; 30-minute observation deadline.
- running → verifying: inspect via a new bounded SSH connection. Acknowledged
  request plus matching state (changed StartedAt for restart) is required for
  succeeded. Otherwise unknown with observed state if possible. Finish and audit
  share one transaction; retry only persistence, never Docker operations.
- Controller restart: mark queued jobs failed (not dispatched); running/verifying
  jobs unknown with audit. Never replay. The operator inspects before retrying.
- Graceful controller shutdown stops admission, drains HTTP and waits up to 60s
  for accepted jobs; if killed or deadline exceeded, startup recovery applies.
  The app does not force-kill remote containers.

**ADR-010: Re-verified controller lease (v0.1.3).** A PostgreSQL session advisory lock disappears with its session, so holding it once at startup proves nothing after a database restart. The controller re-checks it every 5 seconds and synchronously before admitting a job, and fails closed. This is mutual exclusion for a single active controller, not high availability.

**ADR-011: Honest stop outcomes (v0.1.3).** Reaching the requested state is not the same as a clean shutdown. Exit code 137 and OOMKilled are reported separately. Docker discards the previous exit code on restart, so Kumo says it cannot tell instead of implying success.

**ADR-012: Web terminal as a separate, revocable permission (v0.2.0-alpha.2).** The terminal was planned for v0.6 and brought forward at the owner's request. It reuses the pinned SSH connection with a PTY, carried over a same-origin WebSocket: binary frames for terminal bytes, JSON text frames for control. It is not part of container control, because it can bypass it. SSH window flow control throttles a fast host when the browser is slow. Session recording was rejected for now: it would store passwords typed at prompts.

**ADR-013: Protection by name with a guessed default (v0.2.0-alpha.3).** Choices are stored per server and container name because IDs change whenever Compose recreates a container. Only explicit choices are stored; the default is computed from the image name, so better guesses reach containers nobody configured. The check lives in the worker, next to the stop-time consent, because the browser's earlier inspection is not authoritative.

**ADR-014: Live views as one-way WebSockets (v0.2.0-alpha.4).** They reuse the terminal's connection registry, with its own limit, instead of a second transport. Usage is polled with one-shot Docker samples over one SSH connection; Kumo keeps the previous counters and computes the CPU share itself, because a stream per container would hold one channel each and Docker would send data every second. Log following survives a container restart on the server side, so it stays one connection and one audit entry. Lines carry Docker's timestamps, which lets the page drop repeated ones after reconnecting. Nothing is stored: history belongs to the later monitoring phase.

**ADR-015: Project actions as a chain of jobs (v0.2.0-alpha.5).** Kumo does not run `docker compose`: that needs the files and the CLI, and could recreate containers. Instead it reads the dependencies Compose stores in labels and sends one Docker action per container. Steps are ordinary jobs with a new `pending` state that counts as active, so the one-active-job-per-server rule also protects the gaps. The first outcome that is not a success ends the chain, because continuing could stop a database under a running application.

**ADR-016: Monitoring inside the controller (v0.2.0-alpha.6).** A background service reuses the live usage reader at one sample per minute and stores raw samples for 7 days; charts aggregate them when asked. This keeps one binary and one database, at the price of watching nothing while Kumo is closed. Alerts are rows that open and close, with a unique index for the open ones, so a restart neither repeats nor forgets them. The rules need several samples and separate limits to open and close.

**ADR-017: Text files are written in place (v0.2.0-alpha.7).** Replacing a file atomically would change its owner and its inode, and a container that mounts that single file would keep the old one. Kumo writes a copy first, overwrites in place, reads the result back and then removes the copy. Uploads do the opposite: they are written aside and renamed when complete, since they may be large and usually create new files.

**ADR-018: Logical database copies, streamed (v0.2.0-alpha.8).** Copying a volume of a running database can give a file that does not start, so Kumo runs the dump program of the container itself. The output goes through compression and encryption straight to disk, in chunks whose order and end are authenticated, so neither memory nor a plain temporary file is needed. The final line of the dump is required because an exit code can be lost along the way. Restoring is not a button: it destroys data and depends on stopping the right applications, so Kumo gives the command instead.

**ADR-019: The system page is one fixed read (v0.2.0-alpha.9).** A single script with marked sections runs with the SSH user's permissions, without sudo and without parameters. A missing section means unknown. Changing services or installing packages is left to the terminal.

**ADR-020: Applying files with the server's own Compose (v0.2.0-alpha.10).** ADR-015 avoided `docker compose` for starting and stopping. Applying files is different: reimplementing Compose would be a second, slightly wrong Compose. Kumo repeats the project directory, files and environment files stored in the container labels, and uses `up --dry-run` as the plan instead of guessing. The accepted plan is identified by a hash of the files, the containers and the simulation, computed again just before applying. The output passes through a `tee` that ignores a closed connection, so losing SSH does not stop Compose between two containers.

**ADR-021: Imported projects are ordinary folders (v0.2.0-alpha.11).** Everything arrives in `~/kumo/<name>`, is prepared in a temporary folder and renamed when complete. From there it is a normal Compose project: the plan, the consent and the checks of ADR-020 apply, and it keeps working without Kumo. Archives are rewritten by Kumo as a clean tar instead of being unpacked by whatever tool the server has.

**ADR-022: A catalogue that admits what it does not know (v0.2.0-alpha.11).** Prices are shown only with a source and a date. Lists that companies publish without an account are read on request; copying prices from other pages would break silently and show wrong numbers. Exchange rates that are missing leave the item out of the sum and say so. Kumo does not take part in purchases or use affiliate links.

**ADR-023: Use the proxy that is already there (v0.2.0-alpha.12).** Most servers with a page already have a proxy, and two cannot share ports 80 and 443. Kumo adapts to it instead of installing another. The published sites live only in the proxy's configuration, between marks, so there is no second list to disagree with it and everything keeps working without Kumo. The proxy itself judges each change. `caddy adapt` is used instead of `caddy validate`, which can create log files as another user.

**ADR-024: Earlier files live on the server (v0.2.0-alpha.12).** Storing them in Kumo would mean storing the passwords of `.env` files. Going back only replaces files; the usual plan and consent of ADR-020 decide what happens to the containers.

**ADR-025: An override file instead of `docker network connect` (v0.2.0-alpha.14).** A connection made by hand disappears when the container is recreated. Compose reads an override by itself, with or without Kumo, so the project stays connected; the usual plan shows the change first.

**ADR-026: Folders are read through Docker's archive interface (v0.2.0-alpha.15).** The SSH user usually cannot read files written by containers, and many images have no `tar`. Docker can read and write them in both cases, with the container running or stopped. It hides reading errors by leaving out the end of the archive, so Kumo reads every entry and requires the closing blocks. Restoring goes to a new folder unless asked otherwise.

**ADR-027: Repositories are read with deploy keys, by polling (v0.2.0-alpha.16).** A personal token would open every repository of its owner and would have to travel to the server. A key made there for one project opens only that one, and revoking it is a click in the repository. Kumo usually runs on a private computer that webhooks cannot reach, so it asks. Code is moved first and simulated; containers are touched only if the files are valid, and the previous commit comes back when the new one fails. Git refuses to overwrite files changed by hand.

**ADR-028: Permissions are declared with the routes and read on every request (v0.2.0-alpha.17).** Checks spread over the handlers are easy to forget. A single list, denied by default, can be tested whole. Three levels that include each other, for each server, are easier to understand than dozens of switches; finer ones can be added when somebody needs them. Reading the account from the local database on each request costs little and makes revocation immediate.

**ADR-029: The catalog writes ordinary Compose projects (v0.2.0-alpha.18).** A private template format would tie each application to Kumo. An entry only fills in a Compose file and its `.env`; from there it is a project like any other, with the same review, versions and copies, and it keeps working without Kumo. The files are part of the panel and dated, not downloaded, so nobody can change them from outside.

**ADR-030: The second destination holds the same sealed files (v0.2.0-alpha.19).** Sending what is already encrypted and verified means that the other place needs no trust and no second format: `kumo decrypt-backup` opens either file with the master key. Sending is apart from copying, so a slow connection never delays a copy. The S3 client is a few small requests written here instead of a large SDK, tested against the published example of the signature.

**ADR-031: Services are changed through a short list of refusals (v0.2.0-alpha.19).** Asking for confirmation is not enough for a service whose stop also cuts the only way to start it again. Those are refused, whoever asks; the terminal remains for who needs it.

**ADR-032: Values are written where Compose already looks (v0.2.0-alpha.20).** Keeping the variables of a project in Kumo would make it impossible to start without Kumo. They go to its own `.env`, and the active profiles to `COMPOSE_PROFILES` in the same file, so `docker compose up` in a terminal does exactly the same.

**ADR-033: A test copy is an ordinary project (v0.2.0-alpha.21).** An environment of its own kind would need its own way to start, update and copy. A copy is another clone in `~/kumo` with an override that renames what the two would share, and its first line says whose copy it is, so nothing is stored in Kumo. After writing it, Compose settles the files again and Kumo checks that nothing is shared; otherwise there is no copy.

**ADR-034: A webhook only wakes the check (v0.2.0-alpha.21).** Its message says which commit and branch arrived, but believing it would let whoever knows the address choose what runs. It is verified and then ignored: Kumo asks the repository as always. The secret comes from the master key and the address, so there is nothing else to store.

**ADR-035: A security group of our own in Oracle (v0.2.0-alpha.22).** Oracle replaces a security list as a whole, and it usually holds the rule of SSH: a mistake would leave the server without a way in. Groups only add to what the lists allow, so Kumo writes in one of its own and the rest cannot be lost. The requests are signed here instead of adding Oracle's SDK, which is far larger than Kumo.

**ADR-036: Tasks belong to the server (v0.2.0-alpha.23).** A scheduler inside Kumo would stop with the computer where it runs. The crontab of the user is always there, can be read without Kumo and survives it. A small script notes how each run ended.

**ADR-037: The original watches over itself (v0.2.0-alpha.23).** While a project moves it is stopped, and Kumo may lose its connection at any time. Before stopping it, a process is left in the original server that starts the project again unless Kumo keeps giving signs of life. Kumo removes that order only when the copy already works.

**ADR-038: A copy is good when it restores (v0.2.0-alpha.24).** Reading a file back proves that it is whole, not that the database accepts it. The test loads it in the same image as the real one and compares how many tables there are with how many the copy says it creates. What fails for reasons of the server is told apart from a bad copy, so that the alert is believed.

**ADR-039: Changes that can lock Kumo out undo themselves (v0.2.0-alpha.25).** An open connection proves nothing about the next one. The server keeps the order to go back, and only a new connection cancels it, as with the projects that move.

**ADR-040: Kumo installs itself, and only one works (v0.2.0-alpha.26).** The Kumo of the computer carries the program for Linux and uses the SSH that it already has; nothing is published in a registry. The server only downloads PostgreSQL. All the work of an installation is one script in the server, which ends or undoes itself without the computer. The copy of the database is made by Kumo with `COPY`, because the portable PostgreSQL has no `pg_dump`, and only enters the same version of the tables.

**ADR-041: Kumo does not replace itself (v0.2.0-alpha.27).** It downloads and checks the new version, writes down that it is trying it, and lets something else change the program: the launcher in a computer, the script of the installation in a server. That one waits for the new version to answer and otherwise brings back the previous program and database. The new Kumo reads the note and tells how it went.

**ADR-042: One place says what is true (v0.2.0-alpha.28).** An update can be cut at any moment, so the step that confirms it is a single one: in a computer, replacing one file of state; in a server, renaming two databases in one transaction. Before it the old version is valid, after it the new one, and everything else can be done again. TUF was considered and left for when there is automatic installation or more than one maintainer.

**ADR-043: An update is a list of phases, and a doubt is not an answer (v0.2.0-alpha.29).** The server writes which phase it is in, and each one has a single way out: go back, or tidy up. What serves to go back is erased only after the result is written down. A question that fails stops everything and is asked again two minutes later by cron, with the same script, which takes the same lock as the installation. Cron was preferred to a container with access to Docker, which would have all the power over the server. Joining the launcher and this script in one small program is a good idea for later; it would not have fixed these mistakes sooner.

**ADR-044: A new version looks before touching (v0.2.0-alpha.30).** Taking a version back restores the database of Kumo, not what it did in other servers. So a version that is being installed starts with the same door closed that an update closes, and everything it would do by itself asleep. What opens it is the note that already decides which version is used after a cut: `estado.json` in a computer, a row that the script of the server erases after writing down the version. A third signal could disagree with them. If the note cannot be read the door stays closed, because whoever installs has a limit of time and goes back.

**ADR-045: Kumo joins the proxy, not the other way round (v0.2.0-alpha.34).** A proxy in a container cannot reach a port that only listens in the server, and opening it to every address would put Kumo on the Internet without HTTPS. As with the projects (ADR-025), an extra Compose file puts Kumo in the network of the proxy. It is written again in each installation and returns with the previous version.

**ADR-046: a name that leads to another is a site without a program (v0.2.0-alpha.35).** It is kept in the same marked block of the proxy, with the address where it leads, so the server remains the only source and nothing is duplicated in the database. It answers 308, which keeps the path and the method. The list of all the domains is put together in the browser from the accounts and the servers, at most four at a time.

**ADR-047: an archive is one more way to bring a version (v0.2.0-alpha.36).** It shares with Git the plan, the checks and the way back; only the step that changes the files is different. The archive waits apart and is compared on the server, so the page shows what will happen and not a guess. The files are not one atomic change: what is replaced is stored before, with its name in a list, so the way back exists even after a power cut. Containers are always created again, because a program that reads its files from the folder would continue with the old ones.

**ADR-048: Japanese is offered before its review, and says so (v0.2.0-alpha.38).** The first plan waited for a translator. Texts that nobody can see do not receive corrections, so they are published with a note in Preferences and in the README. The texts live apart from the other two languages, and a test fails if one is missing. The reviews of the market stay in English, where a wrong nuance could change a decision of purchase.

**ADR-049: the public demo is the same panel (v0.2.0-alpha.38).** It is built from the same code with one variable, opens directly in the demo and has no server behind it, so it cannot drift from the real one or reveal anything. Pages that would be empty are not in its menu, and every figure is marked as simulated.

**ADR-050: a database is deleted only when nobody uses it (v0.2.0-alpha.39).** PostgreSQL can throw out the connected programs and MySQL does not even ask. Kumo does neither: a connected program is the best sign that the name is wrong, so it refuses and the person stops the program first. Between the question and the order somebody could connect; PostgreSQL refuses then too, MySQL does not.
