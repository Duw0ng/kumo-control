#!/usr/bin/env bash
# For the ephemeral GitHub-hosted Linux CI runner ONLY.
# Never run on production infrastructure. It creates a local SSH daemon
# and one disposable Docker container, then cleans up both.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "${RUNNER_ENVIRONMENT:-}" == github-hosted ]] || { echo "Requires an ephemeral GitHub-hosted runner."; exit 1; }
fixture="$(mktemp -d)"
cid=""
cleanup() {
  if [[ -n "$cid" ]]; then docker rm -f "$cid" >/dev/null 2>&1 || true; fi
  if [[ -r "$fixture/sshd.pid" ]]; then sudo kill "$(cat "$fixture/sshd.pid")" || true; fi
  rm -rf "$fixture"
}
trap cleanup EXIT
ssh-keygen -q -t ed25519 -f "$fixture/host" -N ""
ssh-keygen -q -t ed25519 -f "$fixture/client" -N ""
cp "$fixture/client.pub" "$fixture/authorized_keys"
chmod 600 "$fixture/authorized_keys"
sudo mkdir -p /run/sshd
cat > "$fixture/sshd_config" <<CONFIG
Port 2222
ListenAddress 127.0.0.1
HostKey $fixture/host
PidFile $fixture/sshd.pid
AuthorizedKeysFile $fixture/authorized_keys
PubkeyAuthentication yes
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
AllowUsers $(id -un)
AllowStreamLocalForwarding local
AllowTcpForwarding local
X11Forwarding no
UsePAM yes
# The keys are in /tmp, which everybody can write; sshd refuses them otherwise.
StrictModes no
CONFIG
sudo /usr/sbin/sshd -t -f "$fixture/sshd_config"
sudo /usr/sbin/sshd -f "$fixture/sshd_config" -E "$fixture/sshd.log"
cid="$(docker run -d --stop-timeout 60 --name "kumo-ci-$RANDOM" alpine:3.22 sh -c 'trap "echo graceful-stop-begin; sleep 40; echo graceful-stop-complete; exit 0" TERM; echo kumo-fixture; while :; do sleep 1; done')"
export KUMO_TEST_SSH_HOST=127.0.0.1 KUMO_TEST_SSH_PORT=2222
export KUMO_TEST_SSH_USER="$(id -un)" KUMO_TEST_SSH_KEY_FILE="$fixture/client"
export KUMO_TEST_SSH_FINGERPRINT="$(ssh-keygen -lf "$fixture/host.pub" | awk '{print $2}')"
export KUMO_TEST_CONTAINER_ID="$cid" KUMO_TEST_SLOW_STOP=1
# Wait until the disposable process installed its TERM trap.
for i in $(seq 1 30); do
  if docker logs "$cid" 2>&1 | grep -q kumo-fixture; then break; fi
  sleep 1
done
go test -v -count=1 -run '^TestLiveFixture$' ./internal/remote || { sudo tail -n 30 "$fixture/sshd.log"; exit 1; }
