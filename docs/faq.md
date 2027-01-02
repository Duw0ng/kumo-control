# Frequently asked questions

[Español](preguntas-frecuentes.md)

**Does Kumo install anything in my servers?** No. It enters through SSH, like you. What it writes are the
projects that you create with it, in `~/kumo`, and its proxy if you ask for it.

**What happens to my applications if Kumo stops?** Nothing: they are ordinary Docker containers. What stops
is the work of Kumo itself: monitoring, daily copies and automatic updates. To keep that going with your
computer off, use **Always-on Kumo**.

**Can I go on using the terminal and Docker Compose?** Yes. Kumo reads the real state every time and does
not keep its own version of your files.

**Why does it ask for the fingerprint of the server?** To be sure that it talks with your server and not with
somebody in the middle. Read it in the server itself with the command of the README.

**My key has a passphrase.** It is not supported yet. Create another key only for Kumo, without one. Kumo
stores it encrypted.

**What is the master key?** `KUMO_MASTER_KEY`, in the `.env` file, encrypts the SSH keys, the tokens and the
copies. Without it nobody can recover them. Keep a copy outside the computer and outside the server.

**I lost the phone of the second factor.** Use a recovery code. If you do not have them either, the owner can
start Kumo once with `KUMO_RESET_2FA=1`; an administrator can reset the one of another user in **Users**.

**I published a project and the address does not answer.** Nearly always ports 80 and 443 are closed. They have
to be open in the server **and** in the panel of the provider, if it has a firewall. In **Domains**, *Check*
says what fails.

**A port is open in Kumo's list, and my firewall says it is closed.** The ports that Docker publishes skip ufw
and iptables. To close one, publish it as `127.0.0.1:8080:80` in its Compose file.

**Do the copies really work?** Each one is read back in full before it counts as good. With **Test every week**
Kumo also restores the newest one in a throwaway database. A copy in the same server does not protect you from
losing the server: add a second destination.

**What does an update of Kumo do with my data?** It makes a copy of its database before. If the new version
does not start, the previous one comes back with its data.

**How do I move to another server?** A project: **Move to another server**. Kumo itself: **Use this one again**
and then install it in the other.

**Does Kumo send data to anybody?** Not about you or your servers. It contacts GitHub to look for versions, the
public lists of prices when you press *Update prices*, and the services that you connect: Cloudflare, Oracle,
Discord, Telegram, your mail or your storage.

**Is it ready for production?** Not yet. It is an alpha. What was tested, and how, is in
[verification](verification.md); what it protects, in [security](security.md).
