#!/usr/bin/env python3
"""Generate an exclusive local .env; never overwrite existing secrets."""
import base64, os, secrets
from pathlib import Path

root = Path(__file__).resolve().parent.parent
path = root / ".env"
data = "\n".join([
    "POSTGRES_PASSWORD=" + secrets.token_urlsafe(32),
    "KUMO_ADMIN_PASSWORD=" + secrets.token_urlsafe(32),
    "KUMO_MASTER_KEY=" + base64.b64encode(secrets.token_bytes(32)).decode(),
    "KUMO_PUBLIC_ORIGIN=http://localhost:8080",
    "",
])
try:
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
except FileExistsError:
    raise SystemExit(".env already exists; nothing changed.")
with os.fdopen(fd, "w") as out:
    out.write(data)
print("Created .env. Store its contents securely; do not commit it.")
print("Use KUMO_ADMIN_PASSWORD from .env to sign in.")
