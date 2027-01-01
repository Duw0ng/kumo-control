# Deploying a website with Kumo

[Español](desplegar-una-web.md)

You need a connected server with **container control** and the **terminal** on, Docker with Compose v2,
and a domain. With the domain in Cloudflare, Kumo makes the DNS record by itself.

## 1. Take the website to the server

In **Import**, choose the server and where it comes from:

| You have | Tab |
|---|---|
| The code in GitHub, GitLab or Gitea | **Git repository**. The best one: later it updates with a button, or by itself. |
| A folder in your computer | **ZIP or TAR file**. For a website that is already built, compress what is inside `dist` or `build`, with `index.html` at the top. |
| Nothing yet | **Catalog**: WordPress, Ghost and others are ready. |

Give it a short name, like `my-site`, and press **Import**. Nothing runs yet.

## 2. Review and run

Kumo recognizes static sites, Node.js, Python, Go, PHP, and whatever brings a `Dockerfile` or a
`compose.yaml`. If they are missing it proposes them: read them and save.

- If it uses variables (keys, addresses), write them in its `.env` first.
- Leave the port on `127.0.0.1`. Once published it is reached through the proxy, with HTTPS.

Review the plan and press **Apply**.

## 3. Give it a domain

In **Domains → Publish**:

1. The first time, if nobody uses ports 80 and 443, install the proxy of Kumo. If you already have
   Caddy or nginx, Kumo uses it and does not touch your other pages.
2. Choose the project and write the subdomain.
3. More names, like `www` or another domain? Add them there. Each one can show the same page or lead
   to the first one.
4. Read what will change and press **Publish**. Then, **Check**.

**My domains** shows all of them. To add another one of the same Cloudflare account, edit its token and
choose it in *Zone Resources*. For another account, add its own token.

Ports 80 and 443 must be open in the server **and** in the panel of the provider.

## 4. Keep it

- **Update:** with Git, open the project and bring the new version. If it does not start, the previous
  one comes back. Automatic updates are optional.
- **Update with a ZIP:** in **Import**, open the project, press **Review and run** and then **Upload a
  new version**. You see what changes before you accept. Your `.env` and the data stay.
- **Copies:** in **Backups**, turn on the daily one of its database and its folders.
- **Alerts:** in **Monitoring**, add its address.

## If something fails

| You see | It is usually |
|---|---|
| Error 502 | The program did not start, or listens on another port. Look at its logs. |
| No answer | Ports 80 and 443 are closed at the provider. |
| The name does not exist | DNS takes some minutes. |
| The build fails | Read the output: a variable, or a `build` or `start` script, is missing. |
