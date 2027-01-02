# Changelog

The project follows Semantic Versioning. Development previews must not be
mistaken for validated production releases.

## [0.2.0-alpha.40] — 2027-01-02 (restoring into read-only containers)

### Fixed
- A copy of folders could be made of a container that is read-only, but not put back in it: Docker
  refused to write. Now it is restored, in a new folder or over the present files.

## [0.2.0-alpha.39] — 2027-01-02 (mail and databases)

### Added
- Alerts by mail, with an account of yours (Gmail or any SMTP server), besides Discord and Telegram.
  The connection is always encrypted, and the account is saved only after a test message goes out.
- **Backups → Status**: databases and users of PostgreSQL, MySQL and MariaDB can be deleted, one at a
  time, typing the name. Kumo refuses while a program is connected, says when the last copy was made,
  and never offers the ones of the system or the administrator.
- Frequently asked questions, in English and Spanish, and forms to report problems.

## [0.2.0-alpha.38] — 2027-01-02 (Japanese and a public demo)

### Added
- The panel, its errors, the catalog and the alerts of Discord and Telegram in Japanese, and a README.
  A native speaker has not reviewed them yet, and the panel says so. The reviews of companies in the
  market stay in English.
- The first time, Kumo opens in the language of the browser, if it has it.
- The demo can be published as a web page with GitHub Pages. It opens directly, contacts no server,
  and now has charts of monitoring and the market.

### Changed
- The menu of the demo leaves out the pages that had nothing to show.

### Fixed
- In Windows, Kumo did not open when another program had taken, by chance, the port of its database.
  Now it uses another one, and when the database does not start the window says why.

## [0.2.0-alpha.37] — 2027-01-02 (getting ready for the beta)

### Changed
- The Go libraries are updated: PostgreSQL, SSH, SFTP, WebSocket and the system ones.
- Two known faults of the SSH library are corrected with them: a hostile server could leave a
  connection of Kumo stuck (GO-2026-6354 and GO-2026-6355).
- The instructions of the README begin from nothing. GitHub follows them in a clean Linux on every
  change, and opens the archive for Windows in a clean Windows.
- GitHub looks every week for known faults in the libraries.
- The threat model says what Kumo does today, and what it does not.

## [0.2.0-alpha.36] — 2027-01-01 (new versions from an archive)

### Added
- **Upload a new version**: a project that came in a ZIP or TAR is updated with another one. Kumo
  shows first what changes, keeps the `.env`, the keys, the database files and the domain, builds it
  and, if it does not work, puts the previous version back by itself.
- The last three uploaded versions can be taken back.

## [0.2.0-alpha.35] — 2027-01-01 (several domains)

### Added
- **Domains → My domains** shows at once every domain of every Cloudflare account, and what each one
  shows in each server. Also the ones that are not in a connected account.
- A project is published with several names in one step, of the same or of different domains. Each
  one shows the same page, or leads to the first one, as `www` usually does.
- Moving Kumo to a domain suggests the ones that you have.

### Fixed
- Moving Kumo to a domain makes the DNS record before the web proxy, which asked for the certificate
  too early and showed an error of HTTPS for some minutes.
- The records of a domain could be looked at with another domain chosen.

## [0.2.0-alpha.34] — 2027-01-01 (Kumo with a domain)

### Added
- Kumo in a server can have a domain when the web proxy is a container: it joins the private network
  of the proxy and opens no port. Going back to private takes it out.
- When the proxy cannot reach a project that you publish, Kumo offers to connect them at once,
  instead of leaving an error 502.

### Security
- Before putting on the Internet a Kumo that already lives in a server, the second factor is asked to
  the accounts of that one. Before, the ones of the computer were looked at.
- The database of Kumo has a name of its own, which a project of the same network cannot take by
  having a service called `db`.

## [0.2.0-alpha.33] — 2027-01-01 (catalog and security)

### Added
- The catalog goes from 13 to 60 applications, with a search and groups: websites, databases, files,
  notes, media, development, monitoring, artificial intelligence, home and games. GitHub installs
  each one and waits until it answers, now and every month.
- It says which applications have no image for ARM servers.
- A guide to deploy a website.

### Security
- Wrong codes of the second factor are also counted by account, not only by address.
- Many passwords sent at once are refused before they are checked.
- Who manages the server where Kumo lives could read its keys without being an administrator. That
  permission cannot be given any more, and installing Kumo tells who has it.
- Checking a site cannot be used to look around the network of Kumo.
- The link of a new version only leads to GitHub.

### Fixed
- The folders of a project where files are uploaded belong to you, not to root.
- The date of a new version, and an icon that Windows did not show.

## [0.2.0-alpha.32] — 2027-01-01 (first update from GitHub)

The first version that Kumo installs by itself from its public page.

### Changed
- React and the tools of the panel, up to date.
- A version is built by pressing a button in GitHub, and its tag is made when it is published.
- The installation with Docker Compose is tested by GitHub on every change.

### Fixed
- The guide says that Docker over SSH also needs `AllowTcpForwarding`.

## [0.2.0-alpha.31] — 2027-01-01 (first public version)

### Added
- The public key of the maintainer. From this version on, Kumo finds and installs the signed versions
  of this repository. The ones before have to be replaced by hand.

## [0.2.0-alpha.30] — 2027-01-01 (a version on trial)

### Added
- A version that has just been installed touches nothing until it is confirmed: it lets look, but it
  refuses changes and does not watch, copy, update projects or send alerts. If it is taken back,
  there is nothing to undo in the other servers.
- Right before installing, the version must still be published, be exactly the one that was accepted,
  and its files are checked again.
- The signer asks which version, and checks the code it comes from, the list of files and each one.

### Changed
- Copies and their sending to a second place, and the check of repositories, also hold the door: an
  update waits for their last writing, or is refused.
- An update is told as done when it was confirmed, not when it started.
- An update in a server whose old Kumo is never replaced stops waiting after a minute.
- The workflow checks every file against the manifest before leaving the draft.
- PostgreSQL is an exact image also in `compose.yaml`.

## [0.2.0-alpha.29] — 2027-01-01 (safe recovery)

After a second external review.

### Fixed
- In a server, going back could be reported as done without the database of before, if PostgreSQL
  did not answer in that moment. Now any doubt stops it, and nothing that serves to go back is erased.
- The note of the installed version is written before erasing what serves to go back.
- The launcher never removes the lock of a PostgreSQL that may be alive.
- An `estado.json` that cannot be read stops the launcher instead of choosing a version by itself.
- After an update the version that answers must be the expected one, not any healthy container.

### Added
- The server finishes or undoes by itself an update that was cut, also after a restart. It needs cron.
- Only one installation at a time in each server, and only one launcher in each folder.

### Changed
- The copies of the launcher are compared by content (SHA-256), not by size.
- Installing Kumo in a server needs `flock`, which almost all Linux bring.

## [0.2.0-alpha.28] — 2027-01-01 (updates, reviewed)

After an external review of the updates.

### Changed
- Versions are signed with a small script apart from Kumo, over the build of the maintainer, and only
  if GitHub built exactly the same. It runs no program of Kumo.
- No automatic installation for now: Kumo tells, and somebody presses the button.
- While Kumo is updated or moved, no change enters: it is waited for before, or refused.
- In a server, the present database is cloned and compared before trying a version, and going back
  changes the names of the two databases at once. Nothing is erased before.
- In a computer, the state of an update is in one file that changes at once.
- A version is looked for again right before installing it: if it was taken back, it is not installed.
- Downloads only go to GitHub, also when they are redirected.
- PostgreSQL is one exact image, and one exact package, checked by its hash.
- The workflow that builds cannot write, the one that writes runs no code, and both leave a draft.

### Fixed
- A cut right when an update was confirmed could join the new program with the old database.
- An update cut in a server is completed, or undone, by the next one.

## [0.2.0-alpha.27] — 2027-01-01 (updates from GitHub)

### Added
- Kumo finds its new versions on GitHub and installs them from Preferences, or by itself at an hour
  that you choose. It copies its database before and goes back if the new version does not start, in
  the computer and in a server.
- Every version is signed outside GitHub. Without a good signature it is not installed.
- `Firmar version.bat` makes the key and signs; `scripts/release.sh` and a workflow build the files.
- A ready folder for Windows in each version.

### Changed
- Kumo in a server refuses a domain that already shows another page.
- The launcher is part of the repository. A power cut in the middle of an update ends in the version
  from before, with its data.

### Limits
- Updates are off until the key of the maintainer is in the program.
- Installations made with Docker Compose from the code are told about new versions but do not update
  themselves.

## [0.2.0-alpha.26] — 2027-01-01 (Kumo in a server)

### Added
- Put Kumo itself in one of the servers, from the panel: it keeps working with the computer off and
  starts with the server. Servers, keys, users, settings and history move with it.
- Two ways to open it: a private one through SSH, with nothing open to the Internet, or a domain with
  HTTPS, which requires the second factor of every administrator.
- Updates of that Kumo from the computer, with a copy before and a return to the previous version if
  the new one does not start.
- The Kumo of the computer rests meanwhile, so that nothing is done twice. It keeps a daily copy of
  the other one, and can take its place again with its data.
- Every Kumo copies its own database once a day, encrypted, and sends it to the second destination.
- Commands `kumo export`, `import`, `health` and `reach`.

### Fixed
- Time zones of scheduled tasks are known in Windows and in images without them.

### Limits
- The copies already made stay in the computer. In the server, copies need a second destination to
  survive the loss of that server.
- An interrupted installation ends by itself in the server; until the page is opened again, both
  Kumos may work at the same time.
- Behind the proxy of Cloudflare, the audit shows the address of Cloudflare.

## [0.2.0-alpha.25] — 2027-01-01 (databases, Linux users, firewall on, certificates)

### Added
- Create a database with a user of its own in PostgreSQL, MySQL and MariaDB, and give a user a new
  password. Kumo makes the password, shows it once and does not keep it.
- Linux users: who has an account and which SSH keys let them in. Create, block, delete, add and
  remove keys. The user and key that Kumo enters with are protected.
- Turn ufw on in a server without a firewall, with SSH and the chosen ports open. If Kumo cannot
  enter again, the server turns it off by itself.
- The certificate that the server shows for each of its sites: who issued it, until when, and what
  is wrong with it.

### Limits
- Databases and database users are not deleted from Kumo, and the password of an administrator is
  not changed.
- New Linux users have no password, only keys. Deleting one keeps its files. Keys in places other
  than `~/.ssh/authorized_keys` are not seen.
- Only ufw is turned on, and only when there are no rules already.

## [0.2.0-alpha.24] — 2026-12-31 (tested copies, Telegram, master key)

### Added
- Test a copy: it is restored in a throwaway database, without network, and what is inside is
  counted. By hand on any copy, or by itself every week for the newest of each plan. A copy that
  does not restore opens an alert. Migration 19.
- Alerts by Telegram, also together with Discord. Kumo finds the conversation by itself.
- The master key can be changed: `kumo new-key` prints one, and with the old one in
  `KUMO_PREVIOUS_MASTER_KEY` every secret passes to the new one at start, all or none.

### Limits
- The test of a database uses the image of the real one, needs 700 MB of free memory and container
  control. By itself it leaves out dumps over 1 GB. Images with their own way to start may not work;
  then it says that it could not be tested, not that the copy is bad.
- Copies of folders are read whole where Kumo runs; they are not sent to the server.
- Copies made before changing the key go on needing the old one. Recovery codes and webhook
  addresses of Git have to be made again, and everybody signs in again.

## [0.2.0-alpha.23] — 2026-12-31 (scheduled tasks, moving projects)

### Added
- Scheduled tasks: make, edit, pause, run now and delete, with the result, duration and output of
  the last runs. They use the cron of the server, so they run with Kumo closed. A task that fails
  opens an alert when monitoring is on. Tasks made elsewhere and systemd timers are shown.
- Move a Compose project to another server: folder, volumes, and the exact images. Both servers are
  checked before; the original is stopped, never deleted, and starts again if anything fails, also
  when Kumo itself goes away halfway. Migration 18.

### Limits
- Times of tasks are those of the server. Only cron: systemd timers are not changed.
- Everything that moves crosses the computer where Kumo runs, and the project is down meanwhile.
- A project is not moved when it uses folders outside its own, full paths, or volumes with special
  options. Volumes without a name are pointed out and not copied.
- If Kumo is closed halfway, the original starts by itself within four minutes, but what was
  already copied stays in the other server and has to be removed by hand.
- Domains, open ports, backups and automatic updates have to be set again in the new server.

## [0.2.0-alpha.22] — 2026-12-31 (ports of Oracle Cloud)

### Added
- Oracle Cloud can be connected with a key of a user of its own. Opening or closing a port then
  does it in the server and in Oracle, and tells how each one went.
- The firewall page shows which ports of the server are closed in Oracle, and which ones are open
  only there.

### Limits
- Kumo uses a network security group of its own and never changes the security lists. What was
  opened from Oracle's console is shown, and closed there.
- One account and one region. IPv6 ports are not opened in Oracle.
- Tried against a simulated Oracle that verifies signatures; not yet against the real one.

## [0.2.0-alpha.21] — 2026-12-31 (webhooks, test copies, firewall)

### Added
- Webhooks of GitHub, GitLab, Gitea and Forgejo for projects with automatic updates. Migration 17.
- Test copies of a project from Git: another clone on the same server with its own data, networks,
  ports and images. The exact version tried there passes to the original with one button, and goes
  back by itself if it does not work.
- Firewall: rules of ufw and iptables, open a port for everybody or for one network, close it.

### Limits
- A webhook needs a Kumo that can be reached from the internet. Without one, the check every five
  minutes goes on.
- A project cannot be copied when it uses the network of the server, fixed addresses or writable
  folders outside its own, or when it has an override of its own. It needs Docker Compose 2.24.4.
- A test copy starts with the `.env` of the original: what points to outside services must be changed.
- Kumo does not turn a firewall on or off, nor removes the rule of SSH. firewalld is not supported.

## [0.2.0-alpha.20] — 2026-12-31 (variables, databases, traffic)

### Added
- The review of a Compose project tells which variables have no value and lets you fill them.
  They are written in its `.env`, keeping the other lines and comments.
- Compose profiles can be turned on and off from the same place.
- Status of PostgreSQL, MySQL, MariaDB and Redis: version, connections, databases with their
  size, users and administrators. Redis that saves nothing to disk is pointed out.
- Network traffic of the server, live and in the history, and temperature of the processor when
  there is a sensor, with an alert at 85 °C. Migration 16.

### Fixed
- Opening Kumo right after closing it could fail, because the database had not released it yet.

### Changed
- The warnings of Compose about variables without a value are replaced by that list.

### Limits
- The list of variables needs Docker Compose 2.24 or later; with an older one its own warnings
  are shown as before.
- Turning a profile off does not stop its containers.
- Virtual machines normally have no temperature sensor.

## [0.2.0-alpha.19] — 2026-12-31 (second destination, Redis, services)

### Added
- Second destination for copies: a folder on another disk or an S3 bucket (R2, B2, AWS, MinIO).
  Files travel already encrypted, one at a time, and an alert opens while they cannot be sent.
  If the first file is lost, downloads and restores use the second one. Migration 15.
- Copies of Redis and Valkey, checked with the checksum of Redis itself, and the command to
  restore them, with or without append-only file.
- Services of the server: state, end of the log, start, stop, restart and start with the server.

### Changed
- Deleting a copy, by hand or by its plan, also deletes it from the second destination.
- Sizes under one MiB are shown in KiB.

### Limits
- Services that keep the server reachable (SSH, network, firewall, systemd) are not touched, and
  Docker can be restarted but not stopped. The SSH user needs `sudo` without a password.
- A Redis password written only in its configuration file is not found.
- Copying Redis needs room for a temporary file inside its container.
- Second destination and first are kept equal: neither protects from deleting a copy by mistake.

## [0.2.0-alpha.18] — 2026-12-31 (renewals and catalog)

### Added
- Renewals: domains, servers and services with their cost, period and date. The date of a
  domain is read from its public registry. An alert opens the chosen days before.
- Monthly and yearly cost for each currency, without converting between them.
- Catalog of thirteen applications in Import. Each one becomes an ordinary Compose project
  with generated passwords, and is reviewed before running like any other.
- Messages can be silenced for some hours. Alerts are still recorded, and a summary is sent
  at the end. Migration 14.

### Fixed
- The side menu did not scroll: on a low screen its last entries were out of reach.

### Limits
- Some registries do not publish the expiry date (several country domains): it is typed by hand.
- Kumo does not renew or pay anything.

## [0.2.0-alpha.17] — 2026-12-31 (accounts)

### Added
- Users with a permission on each server: view, operate or manage. Without one, the server
  does not exist for them. Administrators reach everything; only the owner changes them.
- Second factor with any authenticator application, and ten recovery codes.
- Sessions survive a restart of Kumo, can last 30 days if chosen, and can be ended one by one.
- Changing a permission, blocking or deleting an account closes its terminals, live views and
  transfers at once.
- The audit and the jobs name who did each thing. Migration 13.

### Changed
- The owner keeps the password of the configuration and may leave the user name empty.
  Changing that password ends the owner's sessions.
- Everybody has to sign in once after this update.
- vite 6.4.6: fixes for its development server, which Kumo does not ship.

### Limits
- “Manage” includes a real terminal: that person can do whatever the SSH user can.
- A job already sent to Docker finishes even if its author loses the permission.
- Kumo does not send mail: a temporary password is delivered by hand.

## [0.2.0-alpha.16] — 2026-12-31 (complete Git, Docker resources)

### Added
- Private repositories: Kumo creates one key per project on its server, to add to the
  repository as a read-only deploy key.
- See what is new in the repository, switch branch, return to an earlier commit, and a
  record of the updates made.
- An update that does not build, start or pass its health check goes back to the previous
  version by itself. New files with errors never reach the containers.
- Optional automatic updates per project, every five minutes. A version that asks for more
  permissions is not applied, a failed one is not tried again, and both raise an alert.
- Docker resources: remove unused images, volumes, networks and stopped containers; create
  volumes and networks; connect and disconnect containers; pause.
- Filter and CSV export of the audit. Roadmap status in docs/roadmap.md. Migration 12.

### Changed
- Applying a project waits for the health checks of its new containers, up to three minutes.

### Limits
- Going back restores files and containers, not data. Builds run on the server's own Docker.
- Automatic updates need Kumo running.

## [0.2.0-alpha.15] — 2026-12-31 (copies of folders)

### Added
- Copies of the folders a container keeps on disk: game worlds, uploads, settings. By hand
  or once a day, encrypted and read back like the ones of databases, also with the
  container stopped. For Crafty it suggests its own backups and its settings.
- Restore a copy of folders from the panel, into a new folder next to the present files or
  over them. Replacing needs the container stopped and its name typed.
- Progress and cancel for copies and restores.
- Copies stop before the disk of this computer has less than 1 GB free.
- Migration 11.

### Limits
- A file being written during the copy can end up half copied. Stop the program first, or
  copy the backups the program makes itself.
- Single mounted files are not copied, only folders. Each daily copy is a full one.
- Restoring over present files does not delete the ones created later.

## [0.2.0-alpha.14] — 2026-12-31 (proxy in a container)

### Added
- When a proxy in a container cannot reach a project, usually because of the server's
  firewall, Kumo can put the project in the proxy's Docker network. It writes a small
  override next to the Compose file, shows the usual plan, and publishes again.
- It refuses when both networks have a service with the same name, because Docker could
  send visits or connections to the wrong one.

### Fixed
- Checking a published name depended on one DNS server that some networks block. Several
  are tried now, and the message no longer blames the DNS account.

## [0.2.0-alpha.13] — 2026-12-31 (Cloudflare token messages)

### Fixed
- The Global API Key was sent as if it were a token and only produced a generic error. It
  is now recognized and explained.
- Connecting shows the reason given by Cloudflare, and tells an unknown token from a
  valid one that lacks a permission.
- The token is found inside a pasted `Bearer` header or curl command.

## [0.2.0-alpha.12] — 2026-12-31 (domains and earlier versions)

### Added
- Publish a project with its own name and HTTPS. Kumo finds out which program answers on
  ports 80 and 443 and uses it: Caddy in a container or on the system, or nginx on the
  system (certificates with certbot). If there is none, it offers its own Caddy as one
  more Compose project.
- Kumo adds marked blocks, or its own files, and leaves the rest alone. A name that is
  already configured is refused. If the proxy rejects the change, the previous
  configuration is put back.
- Check a published name from outside: DNS, certificate, firewall and the program itself.
- DNS records of Cloudflare domains: list, search, add, change, delete and download a
  copy. The publishing form creates the missing record.
- Earlier versions of Compose files: each successful apply keeps a copy on the server
  (the last 20). They can be compared and put back.

### Limits
- Only Cloudflare for DNS. nginx inside a container, Traefik, Nginx Proxy Manager and
  others are detected but must be configured by hand.
- Versions start with the first apply made with this Kumo. Files named with `env_file`
  or mounted in containers are not part of them.
- DNS tokens are not included in the configuration export.

## [0.2.0-alpha.11] — 2026-12-31 (import and market)

### Added
- Import projects into `~/kumo` on a server: a public Git repository, a ZIP or TAR file, a
  Docker image, a `docker run` command or pasted Compose files.
- Projects without Compose files: Kumo recognizes Dockerfile, Node.js, Python, Go, PHP and
  static sites and proposes the files, which can be edited before saving. Nothing runs
  until the plan is reviewed.
- Before running, a list of what gives a container power over the server or opens ports.
- For imported projects: rebuild, update from Git, and remove the containers keeping
  files and volumes.
- Market: 162 companies from 66 countries with pros and cons, side-by-side comparison,
  servers with prices, every domain extension in the IANA list, availability through the
  official registries, all countries with an official domain, and a planner that compares
  the cost of several options over up to 15 years. It buys nothing.
- Migration 10.

### Limits
- The catalogue is not every company in the world; others can be added by hand.
- Live server prices come only from the companies that publish them without an account:
  Vultr, Linode and OVHcloud. Domain prices come from Porkbun. A few more were checked by
  hand and carry their date and source. The rest say that there is no verified price.
- Pros and cons are Kumo's own review from public information.
- Private repositories are not supported.

## [0.2.0-alpha.10] — 2026-12-31 (Compose files)

### Added
- Apply the Compose files of a project. Kumo first runs Compose's own simulation and
  shows which containers would be recreated, created or left alone, together with
  undefined variables and errors in the files.
- Applying needs the terminal permission and container control. Recreating protected
  containers needs the project name; a default stop time needs acceptance.
- If the files or containers changed since the review, nothing is applied.
- Download newer images without restarting anything.
- The output is shown while it runs. Afterwards Kumo checks that the containers match
  the files and stay running: one that keeps failing is reported as an error.
- Migration 9.

### Limits
- Only projects whose files are on the server and readable by the SSH user.
- Containers removed from the files are listed but not deleted. Volumes and networks
  whose settings changed are kept as they are.
- There is no automatic return to the previous version.
- The output is kept in memory only, for the last 20 actions.

## [0.2.0-alpha.9] — 2026-12-31 (system)

### Added
- System page, read-only: systemd services with the failed ones first, listening
  ports with the interfaces that accept connections and the container behind each,
  the processes using the most memory, and pending apt updates or restart.
- What the server cannot tell is shown as unknown, not as zero.

## [0.2.0-alpha.8] — 2026-12-31 (backups)

Not installed separately; part of 0.2.0-alpha.9.

### Added
- PostgreSQL, MySQL and MariaDB copies of databases in containers, on request or daily,
  behind a new permission for each server that needs the administrator password.
- Copies are compressed, encrypted and stored on the machine that runs Kumo. Each one
  must contain the final line of the dump and is read back before it counts as good.
- A plan keeps its newest copies and never deletes manual ones. Failures retry every
  hour and raise an alert, also in Discord.
- Download, and the exact command to restore each copy.
- `kumo decrypt-backup` recovers a copy with only the master key.
- Export and import of Kumo's configuration in a file protected by a passphrase.
- `KUMO_BACKUP_DIR` and migration 8.

### Limits
- Restoring is manual. Volumes, files and game worlds are not copied.
- Daily copies need Kumo to be open; a missed one runs when it starts.
- The copy depends on the root or administrator credentials in the container's own
  environment. If they were changed later, it fails and says so.
- Copies are on one computer: losing it, or `KUMO_MASTER_KEY`, loses them.

## [0.2.0-alpha.7] — 2026-12-31 (files)

### Added
- File browser over SFTP: list, view and edit text up to 1 MiB, create, rename, delete
  files and empty folders, download, and upload up to 2 GiB with progress.
- Saving refuses to overwrite a file that changed meanwhile, keeps its owner,
  permissions and line endings, and verifies the result. A copy of the old content
  stays next to it if the save cannot be confirmed.
- Files whose name suggests keys or passwords ask before opening.

### Changed
- The terminal permission now covers files too: both give the full access of the SSH
  user. **Servers that already had the terminal enabled get the file browser.**
- README describes the current version.
- New dependency: github.com/pkg/sftp (and github.com/kr/fs).

## [0.2.0-alpha.6] — 2026-12-31 (monitoring)

Not installed separately; part of 0.2.0-alpha.7.

### Added
- Monitoring, off by default for each server: one sample per minute, 7 days of history
  for the server and each container, charts and the same data as a table.
- Alerts that open after lasting problems and close by themselves: server not reachable,
  disk, memory or CPU at the limit, container down, unhealthy or restarting repeatedly.
- Web checks every 5 minutes, with certificate expiry 14 days ahead.
- Optional Discord webhook, stored encrypted.
- Migration 7.

### Limits
- Nothing is watched while Kumo is closed.
- A container that ends with exit code 0, or that Kumo stopped, does not raise an alert.
  One stopped by hand outside Kumo with another code does.
- Thresholds are fixed.

## [0.2.0-alpha.5] — 2026-12-31 (project actions and Docker resources)

### Added
- Start, stop or restart a whole Compose project. The plan is shown first, in
  dependency order: what others depend on starts first and stops last. Each
  container can be left out.
- Every step is an ordinary job with all its checks. If one does not clearly
  succeed, the following ones are not sent. The remaining steps can be cancelled.
- When Compose declares `service_healthy`, Kumo waits up to 3 minutes for the
  health check before the next step.
- Projects with protected containers ask for the project name. Containers
  without a stop time need explicit acceptance.
- Docker resources page: images, volumes and networks, and which containers use
  them. Volume sizes are measured on request. Read-only.
- `KUMO_AUDIT_RETENTION_DAYS` (default 365, 0 keeps everything) removes old
  audit events and finished jobs once a day and records the cleanup.

### Changed
- Server CPU, memory, disk and uptime are now live, also without Docker.
- **Audit events and finished jobs older than a year are now deleted by
  default.** Set the variable to 0 to keep them.
- Migration 6 adds project steps to `container_jobs`.

### Limits
- Restarting a project restarts each container in order; it does not stop them
  all first. It does not run `docker compose`: files, images and configuration
  are not applied or changed.
- If Kumo closes during a project action, the remaining steps are not sent later.

## [0.2.0-alpha.4] — 2026-12-30 (live usage and logs)

### Added
- Live CPU and memory per container, with totals per Compose project, every
  5 seconds over a single SSH connection. It can be turned off and stops after
  a minute in a hidden tab. CPU is the share of the whole server; memory
  leaves out reclaimable file cache, like `docker stats`.
- Live logs: the last 200 lines and then new output, with pause, filter, local
  time and a larger window. When the container stops, the view waits and
  continues with the next run. Dropped connections are retried.
- The container list reloads when a container starts or stops outside Kumo.
- WebSockets `/servers/{id}/usage/stream` and
  `/servers/{id}/containers/{container}/logs/stream`.

### Changed
- Log lines are shown without terminal color codes.
- Log access is audited when it starts and when it ends.

### Limits
- 8 live views at once for the whole controller, 4 hours each. The page keeps
  the newest 5000 log lines. The last-200-lines endpoint is unchanged.
- The server cards at the top are still refreshed by hand.

No database migration.

## [0.2.0-alpha.3] — 2026-12-30 (protected containers and project review)

### Added
- Protected containers: stopping or restarting one requires typing its exact
  name. The worker checks it against the name Docker reports just before
  acting, so another client cannot skip it.
- Databases and game servers are protected by default, guessed from the image
  name. Any container can be protected or unprotected from Details; removing
  protection also asks for the name. Changes are audited.
- Project review: configuration hints for every container of a project.
- Optional terminal in its own browser tab, and a larger terminal window. The
  tab is a new session; the first one stays open if something was typed in it.
- The browser asks before closing or reloading a terminal in use.

### Changed
- Hints have a level and a tone that depend on the kind of container. A missing
  stop time is important for a database or game server and a note for a web
  server.
- The terminal explains which user it runs as inside a container.
- Migration 5 adds `container_protection`, keyed by server and container name.

### Known limits
- Protection covers Kumo's own buttons and API. It does not cover the terminal
  or commands run outside Kumo.
- Renaming a container returns it to the default for its image.
- API clients that stop or restart a database or game server must now send
  `confirmName`.

## [0.2.0-alpha.2] — 2026-12-30 (web terminal)

### Added
- Interactive terminal for a server, and for a shell inside a running container.
- Separate per-server permission, off by default and also after upgrading.
  Granting it asks for the administrator password again and shares the login
  limiter; revoking it is immediate and closes open terminals.
- Terminals close on logout, session expiry, permission change, unlinking,
  controller shutdown, 30 minutes without typing or 4 hours. At most 4 at once.
- Opening, closing and its reason are audited. Typed or printed text never is.

### Changed
- The page carries a per-response style nonce for the terminal library. Inline
  scripts and any other inline style remain blocked.
- New dependencies: coder/websocket (ISC), @xterm/xterm and addon-fit (MIT).
- Migration 4 adds `servers.terminal`, false for every existing server.

## [0.2.0-alpha.1] — 2026-12-30 (Application Manager, first read-only step)

### Added
- Containers grouped by Compose project, with standalone containers last. The
  filter also matches project and service names.
- Container details: stop time, restart policy, health, networks, where its data
  lives, Compose project, service and files. Read-only, with an explicit field
  allowlist: environment variables, commands and other labels are discarded.
- Configuration hints: missing stop time on containers that store data, no
  restart policy, no external storage, anonymous volumes, Docker socket access
  and privileged mode.
- `GET /servers/{id}/containers/{container}/details`.

No database migration. Compose files are not opened or changed yet.

## [0.1.3] — 2026-12-30 (engineering and quality development preview)

### Fixed
- v0.1.2 did not compile: `action`, `logs` and `demux` had been removed from
  `internal/remote/docker.go`. Restored.
- Anonymous callers could forge "admin logged out" audit rows and push real
  events out of view. Logout is audited only for a valid session; rows caused
  by unauthenticated callers are capped at 60 per minute and the excess is
  summarized.
- A stop that ended in SIGKILL (exit 137) or out of memory was shown as
  verified. It is now reported as not clean, and audited as `forced`.
  Restart states that Docker does not report how the process ended.
- The single-controller lock was lost forever after a database restart. It is
  now checked every 5 s and before each job; without it, new actions are
  blocked and readiness returns 503 `controller_inactive`.
- A definite Docker refusal is reported as not executed instead of uncertain.
- Missing permission on the Docker socket is detected with real OpenSSH errors.
- Login limiter groups IPv6 clients by /64.

### Changed
- Published ports are listed before container-only ports, wide ranges first.
- Audit pagination (`GET /audit?before=<id>`).
- No directory listing for static files; immutable caching for hashed assets.
- Reproducible builds: `go.sum`, `package-lock.json`, `npm ci`. CI checks
  gofmt, Prettier and `go mod tidy -diff`.

No database migration. See docs/verification.md.

## [0.1.2] — 2026-12-30 (development preview)

### Safety and jobs
- Safe container inspect shows configured StopTimeout. For unset defaults,
  require explicit warning/consent before Stop/Restart; worker revalidates
  immediately before dispatch. No timeout override or remote kill.
- Persist container name observed via Docker inspect, show name and ID;
  preserve bounded Docker rejection reason and stable error code.
- Add direct Runner.Run failure-path, retry, reconciliation, default timeout,
  and success cases without real infrastructure.

### Session, health, errors and ports
- Restore existing session after F5, clear UI on 401, idempotent logout.
- Separate liveness and database readiness; Compose uses readiness.
- Per-IP progressive login throttling, optional explicit trusted proxy CIDRs,
  audit login/logout and source IP. No passwords or tokens logged.
- Stable error codes and English/Spanish frontend messages; distinguish SSH
  reachability, auth, timeout, identity and Docker permission/errors.
- Aggregate duplicate and consecutive port mappings, retain listening IPs,
  indicate wildcard bindings, collapsible display.
- Count server name length in Unicode runes.
- Numbered additive migration 3.

### Verification
- User reported v0.1.1 compiled, tests passed and graceful 45-second stop passed.
- 7 pure frontend tests pass here, TS/TSX parses. Full Go build, coverage,
  React typecheck and real infrastructure tests pending for v0.1.2.

## [0.1.1] — 2026-12-30 (safety development preview)

### Fixed / added
- Remove the hardcoded Docker stop/restart `t=8` override; respect the daemon's
  container-specific grace period. Short handshake/read deadlines no longer
  truncate an accepted action; use a dedicated 30-minute observation deadline.
- Durable background action jobs (HTTP 202), independent of browser connection.
  Pollable state, preflight and post-action inspection, atomic intent/outcome audit.
- One active mutation per server, four concurrent action workers; metrics/logs
  remain available. Prevent unlink or permission changes while its job is active.
- Stop restarting containers; unpause paused containers, with state checks.
- Numbered migration 2 upgrades existing PostgreSQL records without replacing the
  database. Recover interrupted jobs without replaying mutations.
- EN/ES job panel and isolated demo job records.

### Verification
- 5 pure frontend tests pass; TS/TSX syntax, YAML/reference and shell checks.
- Added PostgreSQL job transaction/recovery, HTTP 202/disconnect/concurrency,
  action reconciliation and real disposable 40-second stop / 60-second
  StopTimeout fixture tests. Go, frontend build and live fixture execution remain
  pending in this environment. No external server or local/ launcher modified.
- v0.1.2 session/health/auth/errors/ports issues remain out of scope.

## [0.1.0] — 2026-12-30 (development preview)

### Added
- Go modular HTTP API and PostgreSQL persistence.
- Single-admin login, session management, strict mutation origin checks.
- SSH Linux enrollment and ED25519 host fingerprint pinning.
- Encrypted SSH credentials and per-server container-control flag.
- On-demand Linux metrics and Docker inventory via SSH-forwarded socket.
- Confirmed start/stop/restart, bounded Docker logs, audit records.
- React/TypeScript dashboard, mobile layout, English/Spanish, dark/light mode.
- Isolated interactive demo with simulated permissions and changes.
- Docker Compose build, secret bootstrap, CI workflows, optional integration fixture.
- OpenAPI contract, threat model, roadmap and bilingual READMEs.

### Known limitations
- Go/frontend builds and real SSH/Docker/PostgreSQL integration are not yet
  verified in the creation environment. No dependency lockfiles because package
  registries and compiler were unavailable.
- Single instance and administrator; server-level permission only.
- Requires ED25519 host key and non-passphrase SSH private key, default rootful
  Docker socket, enabled local streamlocal SSH forwarding.
- Metrics/logs on demand; no persistent metrics, no WebSockets, no arbitrary terminal.
