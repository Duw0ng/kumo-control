# Releases

Two builds have to agree: the one of the maintainer and the one of GitHub.

1. Change the version in `internal/model/version.go`, `web/package.json`, `web/package-lock.json`,
   `web/src/version.ts` and `desktop/iniciar.mjs`, and write its dated section in `CHANGELOG.md`.
2. `scripts/release.sh FOLDER` builds it in a clean computer with the exact Go and Node that it asks
   for, from a clean clone of the public repository at that commit. Test those files, and put
   **the whole folder** in `versiones/VERSION/`, next to the signer.
3. Push the commit to `main` and, when CI passes, press **Actions → Release → Run workflow**.
4. The workflow tests, builds and leaves a draft with its fingerprint. Nobody sees it. The tag is
   made when it is published.
5. Run `Firmar version.bat` and type the version. It checks the commit, the list of files and the hash
   of each one, asks for the fingerprint of the draft, and signs only if it is the one of step 2.
6. Attach `manifest.json.sig` to the draft and publish it. From then on, every Kumo offers it.

To take a version back, delete its release or make it a draft again, and publish a newer one that
fixes it.

## The key

Copy the folder `firma` out of the repository and run it from there, so that no change of the code
reaches it. The first time it makes the key in `Kumo firma`, in the folder of your user, encrypted
with a passphrase. Keep a copy of that folder, and the passphrase apart. The public key goes in
`officialKey` (`internal/update/update.go`); it is not a secret. A fork uses its own, or sets
`KUMO_UPDATE_KEY` and `KUMO_UPDATE_REPO`.

## Public demo

`cd web && npm run demo` leaves in `web/demo` the panel with simulated servers, which any web host can
show. To publish it in GitHub Pages: **Settings → Pages → Source: GitHub Actions**, once, and then
**Actions → Demo → Run workflow**. Afterwards it is published again with each change of the panel.
