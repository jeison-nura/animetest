package app

import "context"

// Mailer sends a plain text message to one address.
//
// shortcut: nothing implements or calls it yet; when an SMTP service exists, add the
// adapter under infrastructure and follow docs/superpowers/plans/2026-12-14-cuentas-correo.md.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}
