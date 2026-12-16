# Private-beta role provisioning

Registered users are members only. Roles `publisher` and `admin` are stored
in Auth's `user_roles` table and are **never** assigned by registration or
the public API. Auth applies the additive `0002_roles` and `0003_role_audit`
migrations on startup.

Only trusted platform operators with restricted Auth database access may run
the separate `cmd/roles` executable. It is not an HTTP service and must not
be exposed to customers or built into the public gateway image. Supply
`DATABASE_URL` through the deployment secret mechanism, not command-line
arguments or a checked-in file. Use the authenticated operator's stable
identifier for `--operator-id` and preserve platform/OS access logs so this
operator-provided audit field can be corroborated. Limit database and command
access to the operations group; protect the role audit table in backups.

From `backend/services/auth/`, after an operator verifies the target user's
UUID and account:

```text
go run ./cmd/roles grant  --user-id <uuid> --role publisher --operator-id <operator-id>
go run ./cmd/roles revoke --user-id <uuid> --role publisher --operator-id <operator-id>
go run ./cmd/roles grant  --user-id <uuid> --role admin     --operator-id <operator-id>
go run ./cmd/roles revoke --user-id <uuid> --role admin     --operator-id <operator-id>
```

Each actual grant/revoke and its operator ID are written to `role_events` in
the same database transaction as the role change. Repeating an operation
without a state change is a no-op and does not create a misleading audit event.
Revocation is visible to the next database lookup, but privileged routes
will not enforce immediate revocation until the internal live-role check and
Content/moderation authorization tasks are implemented. **Do not rely on
this command alone to protect the beta.**

The command requires the Auth database schema to be migrated first. On error,
inspect the secured operator logs and database availability; do not paste
database URLs or credentials into tickets or chat.

## Internal current-role checks

Auth requires `SERVICE_ROLE_TOKEN` at startup. Content must receive the
same high-entropy value from the deployment secret manager; this value must
not appear in source, log output, URLs or browser requests. The local Compose
file requires operators/developers to set the variable explicitly before
starting services. Rotate it by coordinating Auth and Content deployments.
Production service traffic needs a protected internal transport/network.

Content calls `POST /internal/roles/check` directly on Auth (not through
the public gateway), with `Authorization: Bearer <service credential>` and
body `{"userId":"<uuid>","role":"publisher"}`. Auth returns
`{"allowed":true|false}` after reading the current database state; invalid
credentials are rejected and unavailable lookups must deny privileged
operations. The gateway proxies `/auth/*` but not `/internal/*`; never
move this endpoint under `/auth/`.

## Browser sessions

For private-beta HTTPS, set `WEB_ORIGIN` to the exact web origin, for example
`https://app.example.com`, and leave `AUTH_INSECURE_LOCAL_COOKIES` unset.
The API should be on a separate hostname at the same site; TLS must terminate
at the trusted edge. Auth sets a host-only `__Host-mnglib_refresh` cookie:
Secure, HttpOnly, SameSite=Lax, Path=/, with no Domain. Browser requests
changing session state must carry the exact web `Origin`. Gateway CORS uses
the same `WEB_ORIGIN` and allows credentials only for that origin.

For **localhost HTTP development only**, explicitly set
`WEB_ORIGIN=http://localhost:3000` and `AUTH_INSECURE_LOCAL_COOKIES=1`
before using the local Compose file. Auth then checks that both browser
origin and API host are localhost/loopback and uses a distinct host-only
`mnglib_refresh_dev` cookie. Never use this setting in a deployed beta.

Browser clients use `/auth/browser/login`, `/auth/browser/refresh` and
`/auth/browser/logout`; refresh credentials do not appear in their JSON
responses. `/auth/login`, `/auth/refresh` and `/auth/logout` take and return
tokens in the body and are the API for native (mobile and desktop) clients,
which must keep the refresh token in the platform's secure storage. The web app
must not use them for sessions.

## Signing key and JWKS rotation

Auth refuses to start without `AUTH_PRIVATE_KEY_FILE`, a read-only
deployment-secret mount containing one RSA private key in PKCS#8 PEM
format (2048 bits or stronger). Local Compose requires the operator to set
`AUTH_PRIVATE_KEY_HOST_PATH` to a private, untracked file mounted read-only
inside the Auth container; do not place key material in the repository or
container image. Back up the key in the deployment secret manager; losing it
invalidates issued access tokens and needs a planned recovery.

To rotate, first provision the new private key and its **public** key (PKIX
`PUBLIC KEY` PEM). While Auth still signs with the old private key, put the
new public key in `AUTH_PREVIOUS_PUBLIC_KEY_FILES` and restart/reload Auth;
verify JWKS contains both keys and wait until all gateways fetch the new
public key. Then switch `AUTH_PRIVATE_KEY_FILE` to the new private key and
put the old **public** key in `AUTH_PREVIOUS_PUBLIC_KEY_FILES`. The field is a
comma-separated list of absolute mounted paths to verification-only files.
Verify JWKS still contains both IDs; the new key now signs new tokens while
old tokens remain verifiable. Keep the old public key available for at least
the 15-minute access-token lifetime plus the gateway's 10-minute JWKS
refresh/cache interval and a 5-minute skew/rollout allowance (at least
30 minutes after the last token was signed with the old key). Then remove
the old public path and restart/reload Auth.
Never copy or publish an old private key as rotation material. A deployment
using only the local Compose file must separately mount previous public
keys when rotation is needed.
