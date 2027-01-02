# Security model / Modelo de amenazas

**Preview only.** Kumo is a privileged control plane for operator-owned machines.
Compromise of the control plane can compromise any linked credential's target.
Do not treat it as a multi-tenant security boundary.

## Trust boundaries and controls

| Threat | What Kumo does | What remains |
|---|---|---|
| Somebody between Kumo and a server (SSH) | The operator gives the ED25519 fingerprint, and it is checked before signing in, on every connection | A changed host key means unlinking and registering again; only ED25519 |
| Theft of stored credentials | AES-256-GCM with the registration as associated data; the API and the audit never return them; the master key can be changed | The master key is in the environment of the process. Whoever has it and the database has every server. Keys with a passphrase are not accepted |
| Theft of a session or a password | Second factor, attempts limited by account and by address, sessions stored as hashes and revoked at once, HttpOnly and SameSite=Strict cookies, password again for the delicate permissions | The second factor is optional. Without `KUMO_TRUSTED_PROXY_CIDRS`, everybody behind a proxy shares the limit of one address |
| A user that does more than allowed | Every route is denied unless it says who can use it; a permission for each server | Managing a server with Docker is, in practice, being root in it |
| Actions sent from another page (CSRF) | Exact `Origin` in everything that changes something and in the WebSockets, strict JSON, no CORS, CSP | A proxy has to keep the origin |
| Commands injected in a server | Fixed commands, quoted values, names with strict patterns, Docker through its API | The terminal is a shell on purpose: it has its own permission, off at the start |
| Harm by mistake | Plan before acting, confirmation, typed names for what is protected, one action at a time in each server, no retries when the result is unknown | Data is only recovered from a copy |
| Code of others: catalog, Git, archives, images | Nothing runs before it is seen with its warnings; links and devices of archives are dropped; an update that asks for new permissions stops | An image can do harm by itself. Builds use the Docker of the server, without isolation |
| A false update of Kumo | Signed with a key that is not in GitHub nor in Kumo; two builds have to agree; every file checked; trial with a way back | Whoever gets the key and its passphrase can sign. There is no revocation: it needs a new version by another way |
| Libraries with known faults | Fixed versions with their hashes, images by digest, a weekly check in GitHub | Unknown faults. Kumo does not check the images of your projects |
| Secrets in logs | Not stored nor audited; only for who has permission in that server | The programs can write them; Kumo does not hide them |
| A changed audit | Nothing is done if its intent cannot be written; export to CSV | Whoever manages the database can change it; it is not a chain |
| Requests to internal addresses | Only administrators add servers and web checks; limits of time and size | An administrator can reach whatever Kumo reaches |
| A server that lies | Limits of size, text shown as text, strict reading | Everything that it says about itself can be false |
| Overload | Limits of size, of time and of simultaneous work. 50 servers use 29 MB | One single Kumo; no protection against a flood from many addresses |
| Loss of Kumo | Copies of itself, second destination, tests of restoring | Without the master key the copies are useless: keep it elsewhere |

## Deployment checklist

- Keep `.env` readable only by the operator; the bootstrap script creates mode
  0600 on POSIX. Docker host administrators can inspect process environment.
- Keep the controller port loopback-bound or behind an authenticated HTTPS edge;
  set the exact external origin and ensure TLS is correct.
- Restrict network reachability to authorized management subnets; never expose
  PostgreSQL or Docker Socket publicly.
- Use a dedicated SSH key and account. Limit remote key scope using OS/OpenSSH
  policy, ensure only necessary commands/forwarding are allowed. Do not assume
  an unprivileged Linux username is safe if it has Docker socket access.
- Review a target's fingerprint using trusted out-of-band information. Do not
  add an automatic trust-on-first-use fallback.
- Back up the database and 32-byte master key separately and restrict both.
- Audit after each change and reconcile if the UI reports unknown outcome.
- Use disposable servers for testing or rehearsing updates. Test restoring the
  database before adding important workloads.

## Disclosure

See [SECURITY.md](../SECURITY.md). No security certification or completed penetration test is claimed.

### Long-running actions and uncertain outcomes (v0.1.1)

Kumo does not choose a Docker stop grace period. Docker may still use its own
configured timeout and SIGKILL policy. Configure workloads for safe shutdown
before controlling them. Kumo's independent 30-minute observation deadline does
not issue a kill request or a retry; after timeout/disconnect the actual observed
state is reported and the result is conservatively marked uncertain. A controller
crash cannot prove the remote outcome, so active jobs are not automatically
replayed. An outcome persistence failure keeps the active database record,
blocking conflicting mutations until recovery; do not work around it on a
production host. Inspect independently and restore database connectivity.

## v0.1.2

Authentication rate limiting trusts only the direct peer by default. Configure explicit proxy CIDRs only for controlled proxies; see the upgrade guide. Access logs store IP, outcome and action but no passwords/tokens. Login requires a durable audit; logout always expires the cookie. Safe container inspect returns only state, name and timeout; missing timeout needs explicit confirmation again at dispatch. Docker rejection diagnostics are bounded, may contain sensitive service details, and are visible only in authenticated job/operation results.

## v0.1.3

Unauthenticated callers cannot attribute events to the administrator, and the audit rows they can cause are capped at 60 per minute with a summary of the excess. There is still no automatic retention or cryptographic chain. The single-controller lock is re-verified periodically and before each admission; a controller that cannot prove ownership stops accepting actions. A job already running when ownership is lost is not cancelled.

## v0.2.0-alpha.2: web terminal

A terminal grants everything the SSH account can do, often root through Docker or sudo, and bypasses every per-container confirmation. Enable it only where needed and disable it afterwards.

- Exact Origin check on the WebSocket handshake, which browsers exempt from CORS, plus the normal session cookie.
- Permission per server, off by default. Granting requires the password again, so an unattended browser session is not enough. While it is enabled, an open Kumo session is enough to use it.
- The session is re-validated every 5 seconds.
- Container shells accept only a 64-character hexadecimal ID.
- The audit log records opening and closing, not content. It cannot show what an operator did.
- Output from a hostile host is rendered by the terminal emulator; printed links are inert and clipboard access from the host is not enabled.

## v0.2.0-alpha.3: protected containers

Protection prevents mistakes, not attacks: anyone with the administrator session can remove it by typing the name. It applies to stop and restart sent through Kumo. The terminal and commands run outside Kumo are not covered.

- The worker compares the typed name with the one Docker reports immediately before acting. If the stored choices cannot be read, the action is not sent.
- The typed name is neither stored in the job nor returned by the API.
- A terminal tab address contains the server and container IDs in the URL fragment, which browsers do not send. Opening it still requires a valid session and the terminal permission.

## v0.2.0-alpha.4: live views

- Live usage and logs are read-only and need a session, not the terminal permission. They check the Origin like the terminal, re-check the session every 5 seconds and close on logout, unlinking or shutdown.
- At most 8 exist at once, separate from the terminals. A browser that stops reading is dropped after 30 seconds; until then it slows the source through the SSH window instead of filling memory.
- Logs can contain secrets. They are never stored by Kumo or written to the audit log, which records only who opened them, when, and how the view ended. Terminal escape codes are removed and text is inserted as text, never as HTML.

## v0.2.0-alpha.5: project actions, inventory and retention

- The server recomputes the plan when the action is confirmed. The browser may only choose among its steps, not change their order or add containers. Containers are matched again by their own Compose label, so a host that ignores the filter cannot widen the action.
- Typing the project name covers the protected containers shown in the plan. One protected afterwards is refused by its own check.
- All steps are stored before the first is sent and reserve the server until the last one ends. After a crash nothing is replayed.
- The inventory reads names, sizes and usage. It leaves out other labels, mount paths and options. "Unused" means no container refers to the item, not that deleting it is safe; Kumo offers no deletion.
- Retention deletes audit evidence. The minimum is 30 days, each cleanup is recorded, and 0 turns it off.

## v0.2.0-alpha.6: monitoring

- Off by default. When enabled, Kumo keeps one SSH connection open and only reads. It stops if the controller loses the database lease.
- Web checks request administrator-supplied addresses from the machine that runs Kumo, including private ones. Only the outcome is stored, never the response. Redirects are limited to five and credentials in addresses are refused.
- The webhook address is a secret. Only Discord's own HTTPS addresses are accepted, it is encrypted with the master key, and neither the API, the audit log nor error messages contain it. Messages carry server, container and address names to Discord, with mentions disabled.

## v0.2.0-alpha.7: files

- Files need the terminal permission, granted with the password, because a shell already gives the same access. Unlinking or revoking it ends transfers.
- Each operation opens its own connection. Reads, saves, uploads, downloads, renames and deletions are audited with their path before they happen, never with their content. Listing folders is not audited.
- Downloads are always attachments of a generic type, so a page stored on a server cannot run inside Kumo. Uploads need the exact Origin and a type that forms cannot send.
- Names that suggest secrets need a second explicit request. This prevents accidents; it does not detect every secret.
- Deleting is limited to files, links and empty folders. There is no recycle bin.

## v0.2.0-alpha.8: backups and configuration export

- A copy holds everything in the database, so copying is a separate permission, granted with the password. Revoking it cancels the plans; copies already made stay until deleted.
- The dump runs with the credentials already inside the container. Kumo does not read them, and they do not appear in a command line on the host.
- Files use AES-256-GCM with a random key for each one, itself encrypted with the master key. Changing, cutting or reordering a file is detected. The master key is not in the copies: without it they cannot be read.
- Downloads are decrypted. The downloaded file is plain SQL and is no longer protected by Kumo.
- Error text from the dump program is discarded, because it can quote data. Creating, downloading and deleting are audited.
- The configuration file contains SSH private keys. It is encrypted with a key derived from the passphrase with scrypt. Exporting and importing need the password. Imported servers start without control, terminal, monitoring or backup permission, and their host fingerprint is still verified on connection.

## v0.2.0-alpha.9: system page

- Read-only, with any session, like the rest of the overview. Process arguments are not read because they often contain passwords.
- "All interfaces" describes the server, not the internet: a provider's firewall is outside what Kumo can see.

## v0.2.0-alpha.10: Compose files

- A Compose file can start a container with full access to the host, so applying needs the terminal permission as well as container control.
- Project names and paths come from container labels, which whoever created the container wrote. Names must match a strict pattern, paths must be absolute, and every value is quoted.
- Kumo never answers Compose's questions, so it never accepts replacing a volume, and never removes containers that are no longer in the files.
- The output can contain secrets printed by a build. It is kept in memory for the last 20 actions, needs a session, and is neither stored nor audited.

## v0.2.0-alpha.11: import and market

- Importing needs the terminal permission. Running an imported project is running somebody else's code: the warnings list the usual ways to take over a server, but an image can also do harm by itself.
- Repositories must be public https addresses without credentials, and git is limited to https without prompts. Submodules are not downloaded.
- Archives keep only ordinary files and folders inside the project. Links, devices and special permissions are dropped, and sizes are limited. The upload is a temporary file on the machine that runs Kumo, deleted at the end.
- `.env` files are created readable only by their owner. Passwords inside a pasted `docker run` command end up in the Compose file.
- Updating the market contacts six fixed addresses over HTTPS, only when asked. Domain lookups send the name to the registry of each extension, listed by IANA, and to nobody else. Answers are treated as data and limited in size.
- The planner is stored in Kumo's database and is not encrypted.

## v0.2.0-alpha.12: domains and earlier versions

- The DNS token is encrypted with the master key and never returned by the API. Connecting an account needs the password. Use a token limited to DNS Edit and Zone Read on the domains you need, never the Global API Key.
- Changing or deleting a record compares it with the one that was reviewed. Its previous value stays in the audit log.
- Publishing needs the terminal permission and container control. Programs installed on the system are changed with `sudo`, only if the SSH user can already use it without a password. This is the only place where Kumo uses `sudo`.
- Only names that match a strict pattern reach the proxy configuration, and only the address computed by Kumo is written as destination. The file is replaced only if it is still the one that was read, and a copy is kept in `~/.kumo/proxy`.
- Publishing makes a program reachable by anybody. Kumo adds no login in front of it. Certificates are recorded in public lists, so names are not secret.
- Kumo's own proxy uses the network of the server. Its administration is a socket inside the container, not a port.
- When the program speaks HTTPS with its own certificate, the proxy does not verify it.
- Checking a name asks a public DNS server (cloudflare-dns.com) for it and visits its front page.
- Copies of Compose files stay in `~/.kumo/versions` on the server, readable only by the SSH user, because `.env` files hold passwords. The panel says that such a file changed but does not show it.

## v0.2.0-alpha.14: joining the proxy's network

- A project that joins the proxy's network can reach the other containers of that network, and they can reach it. This is less isolation than an open port behind the proxy, and avoids changing the firewall. Only the published service joins.
- Names that exist on both sides are refused, because Docker would answer them with either container.
- Checking a name can also ask dns.google and 1.1.1.1.

## v0.2.0-alpha.15: copies of folders

- They use the same permission, encryption and verification as copies of databases. Folders are read through Docker, which can read files of any owner: whoever may copy can read everything a container keeps.
- System paths such as /proc, /sys and /dev are refused, and so is the whole disk of the container.
- Restoring also needs container control and the password. Entries keep their owner and permissions and can only land in the folders that were copied.

## v0.2.0-alpha.16: Git and Docker resources

- The private half of a deploy key is created on the server, in `~/.kumo/keys`, readable only by the SSH user. Kumo never receives it. Each project has its own; add it without write access.
- The identities of github.com and gitlab.com are built in. Other servers are remembered the first time they answer, so that first connection is trusted.
- With automatic updates, whoever can write to the branch can run code on the server. They are off by default and need the project name typed. New privileges in the Compose file stop the update, but a Dockerfile or the program itself can still do harm.
- Actions started by Kumo appear in the audit with the actor `kumo`.
- Removing a volume deletes its data. It needs its name typed and no container using it, not even a stopped one. Nothing is forced and there is no global prune.

## v0.2.0-alpha.17: accounts

- Every route declares what it needs in one list, `internal/httpapi/routes.go`, and the strictest rule is the default. A test tries all of them with every kind of account.
- Levels on a server: *view* (state, metrics, history), *operate* (also logs, start, stop, restart, pause), *manage* (also terminal, files, projects, resources, copies). Manage equals a shell as the SSH user; with access to Docker that usually means root on that server.
- Only administrators register servers, grant the permissions of each server, and see domains, web checks, notifications, the audit and the users. Only the owner changes administrators, and nobody can change the owner from the panel.
- Passwords are stored with scrypt and a random salt. The owner's stays in the configuration. A temporary password only allows choosing another.
- The session is read from the database on each request, so changes apply at once. Only a hash of its identifier is stored. Remembered sessions last 30 days and end after a week without use.
- Second-factor secrets are encrypted with the master key, and each code works once. An owner who loses the phone and the codes can start Kumo once with `KUMO_RESET_2FA=1`; whoever can edit the configuration already controls Kumo.
- Failed attempts are limited by address, not by account, so that nobody can lock another person out.

## v0.2.0-alpha.18: renewals and catalog

- The dates of domains are asked to public registries over HTTPS with only the name of the domain. The answer can change a date and nothing else.
- Costs and dates are visible only to administrators. No card or account of a provider is stored.
- The passwords of catalog applications are generated in the browser with its secure generator and written to the `.env` of the project on the server. They are not stored in the database of Kumo; earlier versions of the file stay on that server, as with any Compose project.
- Applications of the catalog are third-party software: Kumo reviews how they are started, not their code.
- Silencing stops the messages, never the checks or the record of alerts.

## v0.2.0-alpha.19: second destination and services

- Copies leave Kumo already encrypted. The other place learns the name of the container, the date and the size, not the content.
- Its credentials are stored encrypted with the master key and never shown again. They are only reused for the same address, so nobody can redirect them elsewhere by editing the form. Use a key limited to one bucket.
- Plain HTTP is accepted only for loopback and private addresses. Redirections are not followed.
- Setting the destination needs an administrator and the password.
- The password of Redis is read from its container or its description by Docker and travels by the input of the command, never in its arguments.
- Reading the log of a service and changing it needs the *manage* level; changing it also needs container control. The names are checked against a strict list of characters.

## v0.2.0-alpha.20: variables and databases

- The server tells Kumo only which variables have a value. The values already written are never sent to the panel, and the new ones reach neither the audit nor the database of Kumo.
- A new `.env` is readable only by the SSH user. Names and values are checked, and each value is quoted so that it cannot add another line or variable.
- The status of a database runs fixed questions about its catalogs. It needs the *manage* level and the same permission as the copies, because it uses the credentials inside the container.

## v0.2.0-alpha.21: webhooks, test copies and firewall

- `/api/v1/hooks/…` is the only address, besides the login and the health check, that answers without a session. It needs an unguessable address and a valid signature of the whole message; every failure gives the same answer. At most four are checked at once, up to 5 MB each.
- A test copy never writes in the volumes, networks, ports or images of the original. It has the same read-only key of the repository and a copy of the `.env`.
- Passing a version to production takes the commit from the copy itself, only if it is still a copy of that project and still on that commit.
- Firewall changes need the *manage* level, terminal and container control. The port used by Kumo's own connection, and 22, cannot be closed; before removing a rule by its place in the list, the server confirms that it is still the same one.

## v0.2.0-alpha.22: ports of Oracle Cloud

- The private key is stored encrypted with the master key, is never sent back to the browser and does not appear in the audit. Connecting it needs an administrator and the password.
- The policy that Kumo suggests cannot create, stop or delete machines, disks or users. It can change the security groups and the network cards of the whole account: whoever steals the key could open ports.
- Kumo changes only its own security group, one per network card, and only the rules it wrote there. A rule that lets in the port used by Kumo's own connection is not removed.
- Requests go only to the address of the region, over HTTPS, and redirects are not followed.

## v0.2.0-alpha.23: scheduled tasks and moving projects

- A scheduled task can do all that the SSH user can. Reading and changing them needs the *manage* level and the terminal permission. The audit keeps the name of the task, not its commands, which may hold passwords.
- The commands are kept in `~/.kumo/tasks`, readable only by that user. Kumo edits only its own lines of the crontab, refuses if the table changed meanwhile, and keeps the previous one in `crontab.before`.
- Moving a project needs the *manage* level, container control and the terminal in both servers, and typing its name. Its data, `.env` and read-only Git key pass through Kumo's memory from one SSH connection to the other, and are not written to its disk.
- Folders and volumes are read through containers that are never started, so nothing of the project runs as another user to copy it.

## v0.2.0-alpha.24: tests of copies, Telegram and the master key

- The test container has no network, volumes of the real one, or ports; a limit of 1 GB and one processor; and random passwords. It is removed at the end, and by itself after four hours if Kumo disappears. During the test the data of the copy is in the disk of the server, which already has the original.
- The text of database errors can quote data, so only whether there were any is kept.
- The token of the Telegram bot is stored encrypted and never shown again. The names of containers, servers and addresses in the alerts pass through Telegram, as they do through Discord.
- To change the master key: stop Kumo and make a copy of its database; put the output of `kumo new-key` in `KUMO_MASTER_KEY` and the old one in `KUMO_PREVIOUS_MASTER_KEY`; start it. It is done in one transaction. Remove the old one from the configuration when the start says that no copy needs it, and keep it somewhere safe while copies in the second destination are older.
- If the old key was stolen together with the database or the copies, changing it is not enough: replace also the SSH keys, tokens and passwords that were inside.

## v0.2.0-alpha.25: databases, Linux users and firewall

- The password of a new database travels to the browser once and is not stored or audited. In PostgreSQL the log of orders is silenced in that session. The new user owns its database and, in PostgreSQL, the others lose the right to enter it.
- Public keys are accepted without options, which could run programs. The files of each user are written with that user's permissions, never as administrator, so that a link in their folder leads nowhere else.
- An administrator created here gets `NOPASSWD` in `/etc/sudoers.d/kumo-<name>`, checked with `visudo` first. Whoever uses Docker is shown as powerful as an administrator.
- Blocking sets a date of expiry in the past: unlike a locked password, it also refuses keys. Open sessions go on.
- Before turning the firewall on, SSH is allowed and an order to turn it off in 75 seconds is left in the server. Kumo removes the order only through a new connection.
- Certificates are looked at without being trusted: nothing is sent through that connection.

## v0.2.0-alpha.26: Kumo in a server

- The installation sends the master key and the encrypted database through SSH, to files that only that account reads. Whoever administers that server, or uses its Docker, can read everything that Kumo knows. It asks for the password again and only administrators can do it.
- The panel listens on `127.0.0.1` of the server. Without a domain, only an SSH tunnel reaches it; the tunnel listens on `127.0.0.1:8090` of the computer, another address than the local panel so that their cookies do not mix.
- With a domain, every active administrator needs the second factor first. The forwarded address is believed only then, because only the proxy of the server reaches the port.
- The container runs without root, without capabilities, with a read-only system and an image that contains only Kumo. It has no access to the Docker socket: it enters its own server through SSH, like the others, and checks the same identity.
- Copies of Kumo (`.kumoself`) are encrypted with the master key. Without the `.env` they are useless: keep the key elsewhere. Sessions are never copied.
- Copies before an update (`~/kumo/kumo-control/copies`) are not encrypted again: the secrets inside them are, the rest is not. Only that account reads them.

## v0.2.0-alpha.27: updates

- Kumo holds the keys of every server, so the account of GitHub must not be enough to send it a program. The manifest of each version lists the SHA-256 of its files and is signed with an Ed25519 key that stays, encrypted with a passphrase, in the computer of the maintainer. GitHub never has it.
- Kumo checks the signature before reading the manifest, the version against the name of the release, and the hash of each file before it gets its final name. It never goes to an older version.
- What is signed is the build of the maintainer, and only if the one of GitHub has the same fingerprint. To pass a changed program, both computers must be taken.
- Looking for versions tells GitHub the address of this Kumo and nothing else. It can be turned off.
- If the key is lost or stolen, a new one only reaches the installations by hand.

## v0.2.0-alpha.28: after the review of the updates

- The script that signs is apart (`firma/`), uses only what Node.js brings, runs no program and is never updated by Kumo. Before, it ran the newest Kumo of a folder, which could have taken the key.
- There is no automatic installation until a key can be revoked from afar. If the key is stolen, the way out is by hand: publish it, and install a version with a new key.
- Right before installing, the version must still be published and signed. A failed look forgets what was seen.
- Kumo only asks GitHub and its storage for files, also after redirects. A mirror can only send to itself.
- Not covered by the signature, but fixed by hash: the image of PostgreSQL and its portable package. Each version has to review them.
- Whoever can write in the folder of Kumo can change Kumo and its launcher. Checking the files again at each start would not prevent it, so it is not presented as a protection.

## v0.2.0-alpha.29: recovery

- While a version is tried in a server, the crontab of the user has one more line that runs `~/kumo/kumo-control/recover.sh`; it is removed at the end. Without cron, an update that was cut waits for the next one.
- Going back restores the database of Kumo, not what a new version may have done in other servers meanwhile. Since alpha.30, a version on trial does nothing until it is confirmed.
- In Windows, the launcher cannot see which processes use the database. If PostgreSQL appears open and does not answer, it stops and asks for a restart.

## v0.2.0-alpha.30: a version on trial

- A version that runs is a program with the keys of the servers: being on trial prevents accidents, not a malicious version. Against that there is only the signature.
- The first update from alpha.29 in a server uses the script of alpha.29, which does not know about the trial; from alpha.30 on it is always used. In a computer it already works from alpha.28.
- The signer refuses a version that does not say its commit, so a build for tests cannot be signed by mistake.

## v0.2.0-alpha.33: review of the panel

Reviewed by reading: sessions, second factor, permissions of every route, what each account sees, origin of requests, webhooks, commands sent over SSH, links and content from outside. Not reviewed yet: the contents of copies brought from a hostile server, and load.

- The second factor has its own limit by account. Nobody reaches it without the password, so it cannot be used to lock somebody out.
- Managing a server means a terminal in it. In the one where Kumo lives, that is the `.env` with the master key, so only administrators may manage it. An operator may still stop its containers.
- A permission given before this version stays: check it in Users.
- Accounts that are not administrators can only check sites with an address of the Internet.

## v0.2.0-alpha.34: Kumo behind a proxy in a container

- With a domain, and a proxy that is a container, Kumo joins the network of the proxy. The other projects of that network can reach its page without the proxy, and say that they come from another address: the limit of attempts by address does not stop them. The second factor, its limit by account, and the accepted origin still apply. The database stays in a network apart.

## v0.2.0-alpha.35: several domains

- A name that leads to another one only leads to a site that Kumo published in the same server, always with HTTPS, and never in a chain. Nobody can write a free address there. The site that receives others cannot be removed before them.

## v0.2.0-alpha.36: new versions from an archive

- The archive has the same limits as in an import: only files and folders, always inside the project. A link of the project that leads outside stops the update before anything changes.
- `.env`, keys and database files that already are on the server win over the ones of the archive. A file is only deleted when the previous archive brought it and nobody changed it since.
- It needs the permission to manage the server. New permissions asked by the new files stop it for review, as with Git.
- What is replaced stays in `~/.kumo/uploads`, readable only by the SSH user, for the last three versions. It can contain what the old files had.

## v0.2.0-alpha.39: mail and deleting databases

- The password of the mail account is stored encrypted with the master key and never returned. Kumo speaks with the mail server only over TLS with a valid certificate; if the server does not offer it, nothing is sent, the password included. The names of servers, containers and addresses in the alerts pass through that server and the ones of who receives them.
- Addresses are accepted only bare, so a name cannot add headers or recipients to a message. The answers of the mail server are not shown: they can repeat the account.
- An administrator chooses the mail server, so Kumo can be told to connect to an internal address in those four ports. It learns only whether a mail server answered there.
- Deleting a database needs the permissions to manage the server, to control containers and to read databases, and its name typed again. Kumo checks that it exists, that it is not of the system and that nobody is connected. Nothing is forced: the engine has the last word. It goes to the audit log.
