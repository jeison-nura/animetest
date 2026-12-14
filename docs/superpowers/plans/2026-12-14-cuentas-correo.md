# Verificación de email y recuperación de contraseña: plan de implementación

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

> **En pausa (2026-12-14):** no hay servicio SMTP. Solo existe `app.Mailer`
> (`internal/app/mail.go`). Al retomarlo, la tarea 1 empieza por el adaptador.

**Goal:** Que el registro verifique el correo y que una contraseña olvidada se pueda cambiar.

**Architecture:** Un caso de uso nuevo en Auth (`app.Accounts`) con dos puertos: `Mailer` (SMTP) y `AccountTokenRepo` (Postgres). El correo sale en segundo plano tras responder. La web añade tres páginas bajo `app/(auth)`.

**Tech Stack:** Go 1.24 (`net/smtp`, pgx), Postgres 17, Mailpit, Next.js 16, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-14-cuentas-correo-design.md`

## Global Constraints

- Rama `feat/manga`. Commits en inglés, terminados en `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`. No subir.
- TDD. `gofmt`, `go vet`, `go test ./...`, `go test -tags=integration ./...` en Auth; `pnpm check` en la web.
- Sin dependencias nuevas en Go ni en la web.
- Migraciones aditivas; las aplicadas no se editan.
- Nunca se escriben tokens, correos ni contraseñas en los logs.
- Token: 32 bytes aleatorios; se guarda solo su SHA-256. Verificar: 24 h. Contraseña: 30 min.
- Límites por 15 minutos: 3 correos por dirección (descarte silencioso, sigue 202); 20 peticiones por IP a las cuatro rutas nuevas (429).
- Los enlaces son `${WEB_ORIGIN}/verify-email#token=…` y `${WEB_ORIGIN}/reset-password#token=…`. Se usa `WEB_ORIGIN`, que ya existe, en lugar del `WEB_URL` del diseño.
- Textos de web en inglés, como el resto. Código nuevo de web en `features/auth`.
- Reutilizar `generateRefreshToken`, `hashRefreshToken`, `normalizeEmail`, `decodeJSON`, `writeError` y la validación de contraseña (8 a 128 caracteres).

## Review Focus

1. Alguien bloqueado por intentos fallidos cambia la contraseña: debe poder entrar al momento (tarea 3).
2. SMTP caído: el registro sigue devolviendo 201 y el fallo se registra sin el correo (tarea 3).
3. `"  Ana@X.com "` al pedir recuperación encuentra la cuenta `ana@x.com` (tarea 3).
4. Contraseña nueva demasiado corta: 422 y el enlace sigue sirviendo (tarea 4).
5. Un refresh a la vez que el cambio de contraseña no deja ninguna sesión viva (tarea 2).

---

### Task 1: Envío de correo (6.1)

**Files:**
- Create: `backend/services/auth/internal/app/mail.go`, `internal/infrastructure/smtp/mailer.go`, `internal/infrastructure/smtp/mailer_integration_test.go`
- Modify: `backend/deploy/docker-compose.yml`, `backend/deploy/.env.example`, `.github/workflows/ci.yml`

**Interfaces (produces):**
```go
// app
type Mailer interface { Send(ctx context.Context, to, subject, body string) error }
// smtp
type Config struct{ Host, Port, Username, Password, From string }
func New(cfg Config) (*Mailer, error) // error si falta Host, Port o From
```

- [ ] **Step 1: Test que falla** (`//go:build integration`, con `TEST_SMTP_ADDR` y `TEST_MAILPIT_URL`; sin ellos, `t.Skip`)
  - `TestSendsMailThatArrives`: enviar a una dirección única con asunto `Verificación` y cuerpo con un enlace; `GET /api/v1/search?query=to:<dirección>` devuelve 1 mensaje; `GET /view/<ID>.txt` contiene el enlace.
  - `TestRefusesHeaderInjection` (sin servidor): `Send` con `to = "a@b.io\r\nBcc: x@y.io"` devuelve error.
  - `TestRefusesCredentialsWithoutTLS`: contra Mailpit sin TLS y con `Username` puesto, `Send` devuelve error.
- [ ] **Step 2:** `go test -tags=integration ./internal/infrastructure/smtp/` → FAIL (no compila).
- [ ] **Step 3: Implementar** `Send`: `net.Dialer.DialContext`, plazo de la conexión tomado del `ctx`, STARTTLS si se ofrece, `PlainAuth` solo tras TLS, asunto con `mime.QEncoding`, texto UTF-8.
- [ ] **Step 4: Compose.** Servicio `mailpit` (imagen `axllent/mailpit` fijada a la última `v1.x` que se descargue), puerto `127.0.0.1:8025:8025` con el comentario "solo desarrollo local", como Postgres. `auth` recibe `SMTP_HOST` (defecto `mailpit`), `SMTP_PORT` (`1025`), `SMTP_USERNAME`, `SMTP_PASSWORD`, `MAIL_FROM` (`MNGLib <no-reply@mnglib.localhost>`); documentarlas en `.env.example`.
- [ ] **Step 5: CI.** En el job de `services/auth`: `docker run -d -p 1025:1025 -p 8025:8025 axllent/mailpit:<misma versión>` y las dos variables `TEST_*`.
- [ ] **Step 6:** Con Mailpit levantado, los tests pasan. Commit `feat(auth): send mail over SMTP`.

### Task 2: Tokens de cuenta en Postgres

**Files:**
- Create: `migrations/0004_email_verification.{up,down}.sql`, `internal/app/tokens.go`, `internal/infrastructure/postgres/account_tokens.go`, `account_tokens_integration_test.go`
- Modify: `internal/domain/user.go` (añadir `ErrInvalidToken`)

**Interfaces (produces):**
```go
type TokenPurpose string
const PurposeVerify TokenPurpose = "verify"
const PurposeReset  TokenPurpose = "reset"

type AccountTokenRepo interface {
    CreateToken(ctx context.Context, userID string, purpose TokenPurpose, tokenHash string, expiresAt time.Time) error
    IsVerified(ctx context.Context, userID string) (bool, error)
    // Ambas consumen el token en la misma transacción; domain.ErrInvalidToken si no vale.
    VerifyEmail(ctx context.Context, tokenHash string) error
    ResetPassword(ctx context.Context, tokenHash, passwordHash string) (email string, err error)
}
func postgres.NewAccountTokenRepo(pool *pgxpool.Pool) *AccountTokenRepo
```

Migración: `users.email_verified_at timestamptz`; `UPDATE users SET email_verified_at = created_at`; tabla `account_tokens(token_hash text PK, user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE, purpose text CHECK IN ('verify','reset'), expires_at timestamptz NOT NULL, used_at timestamptz, created_at timestamptz DEFAULT now())`.

- [ ] **Step 1: Tests que fallan** (mismo esquema temporal que `repos_integration_test.go`):
  - `TestVerifyTokenWorksOnce`: válido → nil y verificado; repetido → `ErrInvalidToken`.
  - `TestExpiredOrWrongPurposeTokenIsRefused`: caducado y token de `reset` en `VerifyEmail` → `ErrInvalidToken`.
  - `TestResetPasswordEndsEverySession`: cambia el hash, marca verificado, revoca los refresh tokens, anula el otro token de `reset` del usuario y devuelve su correo.
  - `TestRefreshDuringResetLeavesNoSession`: con un refresh en curso y un reset concurrente, al terminar ambos no queda ningún refresh token sin revocar (repetir 20 veces; se admite que uno de los dos falle por deadlock y se reintente).
  - `TestExistingUsersStayVerified`: usuario insertado antes de aplicar `0004` queda verificado.
- [ ] **Step 2:** `go test -tags=integration ./internal/infrastructure/postgres/` → FAIL.
- [ ] **Step 3: Implementar.** Consumir con `UPDATE … SET used_at = now() WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > now() RETURNING user_id`. `ResetPassword` hace primero `SELECT … FROM users WHERE id = $1 FOR UPDATE`, que espera a los refresh en curso, y después revoca.
- [ ] **Step 4:** PASS. Commit `feat(auth): store single use account tokens`.

### Task 3: Caso de uso `Accounts`

**Files:**
- Create: `internal/app/accounts.go`, `accounts_test.go`, `mail_limiter.go`
- Modify: `internal/app/login_limiter.go`, `service.go` (añadir `func (s *Service) ForgetLoginFailures(email, ip string)`)

**Interfaces (consumes):** `Mailer`, `AccountTokenRepo`, `UserRepo.GetByEmail`, `Hasher`.
**Produces:**
```go
func NewAccounts(users UserRepo, tokens AccountTokenRepo, hasher Hasher, mailer Mailer,
    webOrigin string, forgetFailures func(email, ip string)) *Accounts
func (a *Accounts) SendVerification(email string)                       // no bloquea
func (a *Accounts) RequestPasswordReset(email string)                   // no bloquea
func (a *Accounts) VerifyEmail(ctx context.Context, token string) error
func (a *Accounts) ResetPassword(ctx context.Context, token, password string) error
func (a *Accounts) Allow(ip string) bool                                // 20 cada 15 min

// Register de Service más el correo de verificación.
type VerifyingService struct{ *Service; Accounts *Accounts }
```

El campo privado `dispatch func(func(context.Context))` ejecuta el trabajo en una goroutine con 30 s de plazo, con un máximo de 16 a la vez (se descarta si está lleno, con comentario `shortcut:`). Los tests lo sustituyen por una llamada directa, salvo el que comprueba que no bloquea.

- [ ] **Step 1: Tests que fallan:**
  - `TestResetRequestDoesNotWaitForTheAccountLookup`: con un `UserRepo` que se queda bloqueado, `RequestPasswordReset` vuelve igualmente.
  - `TestUnknownEmailSendsNothing`; `TestEmailIsNormalized` (`"  Ana@X.com "`).
  - `TestVerifiedAccountGetsNoVerificationMail`.
  - `TestFourthMailToAnAddressIsDropped` (3 salen; el cuarto no; pasados 15 min vuelve a salir).
  - `TestMailCarriesTheTokenInTheFragment`: el cuerpo contiene `<origin>/reset-password#token=` y el hash guardado es el de ese token.
  - `TestFailingMailerDoesNotFailRegistration`: `VerifyingService.Register` devuelve el usuario; el log no contiene el correo.
  - `TestPasswordResetUnlocksSignIn`: tras agotar los intentos, `ResetPassword` y luego `Login` no devuelve `ErrTooManyAttempts`.
- [ ] **Step 2:** `go test ./internal/app/` → FAIL.
- [ ] **Step 3: Implementar.** El olvido de fallos borra la cuenta y los pares `email ip` de esa cuenta.
- [ ] **Step 4:** PASS. Commit `feat(auth): verify email and reset password use cases`.

### Task 4: API

**Files:**
- Create: `internal/infrastructure/http/accounts.go`, `accounts_test.go`
- Modify: `cmd/auth/main.go`, `internal/config/config.go` (+ test), `backend/README.md`

**Interfaces (consumes):** tarea 3. **Produces:** `func NewAccountRouter(accounts AccountService) http.Handler` con las cuatro rutas del diseño; `main` la monta en `/auth/verify-email`, `/auth/verify-email/`, `/auth/password-reset` y `/auth/password-reset/`, y usa `VerifyingService` para `NewHandler` y el handler de navegador.

- [ ] **Step 1: Tests que fallan:** tabla con `resend` y `password-reset` → 202 con o sin cuenta y mismo cuerpo; token malo → 422 `invalid_token`; cuerpo malformado → 400; contraseña de 7 caracteres → 422 `validation_failed` y `ResetPassword` no se llama; petición 21 desde una IP → 429 `too_many_attempts`.
- [ ] **Step 2:** `go test ./internal/infrastructure/http/` → FAIL.
- [ ] **Step 3: Implementar.** La configuración falla al arrancar sin `SMTP_HOST`, `SMTP_PORT` o `MAIL_FROM`.
- [ ] **Step 4:** PASS; `make up` y `curl` a `/auth/password-reset` → 202 y el correo aparece en `http://localhost:8025`. Commit `feat(auth): expose email verification and password reset`.

### Task 5: Sin verificar no se publica (6.2)

**Files:**
- Modify: `internal/infrastructure/postgres/roles.go` (`ListForUser` solo devuelve roles de usuarios con `email_verified_at`), `repos_integration_test.go` (los usuarios con rol se verifican), `backend/README.md`

- [ ] **Step 1: Test que falla** `TestUnverifiedUserHasNoElevatedRole`: rol concedido y sin verificar → `HasRole` false; tras `VerifyEmail` → true.
- [ ] **Step 2:** FAIL. **Step 3:** unir con `users` en la consulta. **Step 4:** toda la suite de integración PASS.
- [ ] **Step 5:** Commit `feat(auth): require a verified email to publish`.

### Task 6: Web

**Files:**
- Create: `mnglib/src/app/(auth)/{verify-email,forgot-password,reset-password}/page.tsx`; en `features/auth/ui/`: `verify-email.tsx`, `forgot-password-form.tsx`, `reset-password-form.tsx`, `email-flows.test.tsx`; `features/auth/model/use-link-token.ts`
- Modify: `features/auth/api/auth-api.ts`, `ui/login-form.tsx`, `ui/login-container.tsx` (aviso tras registrarse: `Account created. Check your email to verify it.`), `features/auth/index.ts`

**Produces:**
```ts
authApi.verifyEmail(token: string): Promise<void>
authApi.resendVerification(email: string): Promise<void>
authApi.requestPasswordReset(email: string): Promise<void>
authApi.resetPassword(token: string, password: string): Promise<void>
useLinkToken(): string | null | undefined // undefined mientras no se ha leído el fragmento
```

- [ ] **Step 1: Tests que fallan:**
  - Verificar no llama a la API hasta pulsar `Verify email`; con 422 muestra que el enlace no vale y ofrece reenviar.
  - Sin `#token=`, verificar muestra el formulario de reenvío y la contraseña enlaza a `/forgot-password`.
  - Pedir el enlace muestra `If that account exists, we sent a link.` sea cual sea la cuenta; con 429 lo dice.
  - Contraseñas que no coinciden no llaman a la API; al acertar, lleva a `/login`.
  - El login tiene el enlace `Forgot your password?`.
- [ ] **Step 2:** `pnpm test email-flows` → FAIL. **Step 3:** implementar con `Card`, `Input` y `Button` como `login-form.tsx`; en modo mock las llamadas resuelven. **Step 4:** `pnpm check` y `pnpm build` PASS.
- [ ] **Step 5:** Commit `feat(web): email verification and password reset screens`.

### Task 7: Recorrido completo y cierre

**Files:** Modify `tasks/todo.md` (marcar 6.1, 6.2, 6.3 con las decisiones), `backend/README.md`

- [ ] **Step 1:** `make up` y, en navegador contra el stack: registrarse, abrir el enlace desde Mailpit, verificar, pedir recuperación, cambiar la contraseña, entrar con la nueva y fallar con la antigua. Borrar la cuenta de prueba.
- [ ] **Step 2:** Revisar `docker compose logs auth`: sin avisos inesperados, sin tokens ni correos.
- [ ] **Step 3:** Commit `docs: close phase 6`.
