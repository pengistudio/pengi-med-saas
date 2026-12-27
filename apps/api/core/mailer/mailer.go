package mailer

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"pengi-med-saas/core/config"
	"time"
)

const resendURL = "https://api.resend.com/emails"

// httpClient bounds every send: some run inside background consumers (the SRI
// lifecycle) that must not hang on a slow provider.
var httpClient = &http.Client{Timeout: 30 * time.Second}

type Mailer struct {
	apiKey   string
	from     string
	fromName string
}

func NewMailer() *Mailer {
	cfg := config.Get()
	return &Mailer{
		apiKey:   cfg.ResendAPIKey,
		from:     cfg.SMTPFrom,
		fromName: cfg.SMTPFromName,
	}
}

// SendError is the provider's answer to an email it did not accept.
type SendError struct {
	Status int
	Name   string // Resend's error name, e.g. "rate_limit_exceeded"; may be empty
}

func (e *SendError) Error() string {
	return fmt.Sprintf("resend API error: status %d %s", e.Status, e.Name)
}

// IsTransient reports whether a send failed because the provider could not be
// reached, did not answer, failed itself or was over a limit (IsLimited): the
// same email may go through later. After a missing answer it may even have gone
// out, so only an email with an IdempotencyKey should be sent again.
func IsTransient(err error) bool {
	var sendErr *SendError
	if errors.As(err, &sendErr) {
		return sendErr.Status >= 500 || IsLimited(err) || sendErr.Name == "concurrent_idempotent_requests"
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr)
}

// IsLimited reports whether the provider refused an email for exceeding a limit:
// the requests per second or a quota. That email did not go out.
func IsLimited(err error) bool {
	var sendErr *SendError
	return errors.As(err, &sendErr) && (sendErr.Status == http.StatusTooManyRequests || IsQuotaExceeded(err))
}

// IsQuotaExceeded reports whether the limit is the account's daily or monthly
// quota, which waiting a few minutes does not bring back.
func IsQuotaExceeded(err error) bool {
	var sendErr *SendError
	return errors.As(err, &sendErr) && (sendErr.Name == "daily_quota_exceeded" || sendErr.Name == "monthly_quota_exceeded")
}

// IsKeyReused reports whether the provider refused an email because it already
// got a different one with the same IdempotencyKey.
func IsKeyReused(err error) bool {
	var sendErr *SendError
	return errors.As(err, &sendErr) && sendErr.Name == "invalid_idempotent_request"
}

type resendAttachment struct {
	Filename string `json:"filename"`
	Content  string `json:"content"` // base64-encoded
}

type resendPayload struct {
	From        string             `json:"from"`
	To          []string           `json:"to"`
	Subject     string             `json:"subject"`
	HTML        string             `json:"html"`
	Attachments []resendAttachment `json:"attachments,omitempty"`
}

func (m *Mailer) send(to, subject, html string) error {
	return m.sendWithAttachments(to, subject, html, nil, "")
}

func (m *Mailer) sendWithAttachments(to, subject, html string, attachments []resendAttachment, idempotencyKey string) error {
	if m.apiKey == "" {
		return fmt.Errorf("Resend not configured: RESEND_API_KEY is empty")
	}

	payload := resendPayload{
		From:        fmt.Sprintf("%s <%s>", m.fromName, m.from),
		To:          []string{to},
		Subject:     subject,
		HTML:        html,
		Attachments: attachments,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, resendURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.apiKey)
	req.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		var answer struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&answer) // the status is enough without it
		return &SendError{Status: resp.StatusCode, Name: answer.Name}
	}
	return nil
}

func (m *Mailer) SendEmailVerification(toEmail string, verificationURL string) error {
	html := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: sans-serif; max-width: 600px; margin: 0 auto; padding: 20px; color: #333;">
  <h2 style="color: #0d9488;">Confirme su correo electrónico</h2>
  <p>Gracias por registrarse en Gentoo. Pulse el botón para confirmar su correo y activar su cuenta:</p>
  <p style="margin: 24px 0;">
    <a href="%s" style="display: inline-block; padding: 12px 24px; background: #0d9488; color: white; text-decoration: none; border-radius: 6px; font-weight: bold;">
      Confirmar correo
    </a>
  </p>
  <p style="color: #666; font-size: 14px;">Si el botón no funciona, copie y pegue este enlace en su navegador:</p>
  <p style="color: #666; font-size: 13px; word-break: break-all;">%s</p>
  <hr style="border: none; border-top: 1px solid #eee; margin: 24px 0;" />
  <p style="color: #999; font-size: 12px;">Si no creó esta cuenta, puede ignorar este mensaje. Este enlace expira en 24 horas.</p>
</body>
</html>`, verificationURL, verificationURL)

	return m.send(toEmail, "Confirme su correo electrónico - Gentoo", html)
}

// SendPasswordReset emails the link to choose a new password.
func (m *Mailer) SendPasswordReset(toEmail, userName, resetURL string) error {
	body := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: sans-serif; max-width: 600px; margin: 0 auto; padding: 20px; color: #333;">
  <h2 style="color: #0d9488;">Restablezca su contraseña</h2>
  <p>Recibimos una solicitud para restablecer la contraseña del usuario <strong>%s</strong> en Gentoo. Pulse el botón para elegir una nueva:</p>
  <p style="margin: 24px 0;">
    <a href="%s" style="display: inline-block; padding: 12px 24px; background: #0d9488; color: white; text-decoration: none; border-radius: 6px; font-weight: bold;">
      Elegir nueva contraseña
    </a>
  </p>
  <p style="color: #666; font-size: 14px;">Si el botón no funciona, copie y pegue este enlace en su navegador:</p>
  <p style="color: #666; font-size: 13px; word-break: break-all;">%s</p>
  <hr style="border: none; border-top: 1px solid #eee; margin: 24px 0;" />
  <p style="color: #999; font-size: 12px;">Si no solicitó este cambio, ignore este mensaje: su contraseña sigue igual. El enlace expira en 1 hora y sirve una sola vez.</p>
</body>
</html>`, html.EscapeString(userName), resetURL, resetURL)

	return m.send(toEmail, "Restablezca su contraseña - Gentoo", body)
}

// SecurityAlert describes a sensitive account event the owner is told about.
// Title and Detail are the event's text; never put secrets in them.
type SecurityAlert struct {
	Title  string    // e.g. "Cambiaron su contraseña"
	Detail string    // one sentence saying what happened
	Time   time.Time // when it happened
	IP     string    // client address that did it, may be empty
}

// SendSecurityAlert emails the owner of an account that something sensitive
// changed, so a compromised account gets noticed.
func (m *Mailer) SendSecurityAlert(toEmail, userName string, a SecurityAlert) error {
	esc := html.EscapeString
	ip := a.IP
	if ip == "" {
		ip = "no disponible"
	}
	body := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: sans-serif; max-width: 600px; margin: 0 auto; padding: 20px; color: #333;">
  <h2 style="color: #0d9488;">%s</h2>
  <p>Hola <strong>%s</strong>, %s</p>
  <p style="color: #666; font-size: 14px;">Fecha: %s<br />Dirección IP: %s</p>
  <hr style="border: none; border-top: 1px solid #eee; margin: 24px 0;" />
  <p style="color: #999; font-size: 12px;">Si no fue usted, cambie su contraseña de inmediato y contacte a soporte.</p>
</body>
</html>`, esc(a.Title), esc(userName), esc(a.Detail), esc(a.Time.UTC().Format("02/01/2006 15:04 UTC")), esc(ip))

	return m.send(toEmail, a.Title+" - Gentoo", body)
}

func (m *Mailer) SendContactMessage(toEmail, name, fromEmail, message string) error {
	html := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: sans-serif; max-width: 600px; margin: 0 auto; padding: 20px; color: #333;">
  <h2 style="color: #0d9488;">Nuevo mensaje de contacto — Gentoo</h2>
  <table style="width:100%%; border-collapse: collapse; margin-top: 16px;">
    <tr><td style="padding: 8px; font-weight: bold; width: 80px;">Nombre:</td><td style="padding: 8px;">%s</td></tr>
    <tr style="background:#f9f9f9;"><td style="padding: 8px; font-weight: bold;">Email:</td><td style="padding: 8px;"><a href="mailto:%s">%s</a></td></tr>
    <tr><td style="padding: 8px; font-weight: bold; vertical-align: top;">Mensaje:</td><td style="padding: 8px; white-space: pre-wrap;">%s</td></tr>
  </table>
</body>
</html>`, name, fromEmail, fromEmail, message)

	subject := fmt.Sprintf("Nuevo contacto de %s — Gentoo", name)
	return m.send(toEmail, subject, html)
}

// SendMedicalDocumentEmail sends a generated PDF (medical report or
// certificate) as an email attachment to the given address.
func (m *Mailer) SendMedicalDocumentEmail(toEmail, subject, documentTitle, pdfFilename string, pdfBytes []byte) error {
	html := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: sans-serif; max-width: 600px; margin: 0 auto; padding: 20px; color: #333;">
  <h2 style="color: #0d9488;">%s</h2>
  <p>Estimado/a paciente:</p>
  <p>Le enviamos adjunto su documento en formato PDF.</p>
  <hr style="border: none; border-top: 1px solid #eee; margin: 24px 0;" />
  <p style="color: #999; font-size: 12px;">Si no esperaba este mensaje, ignórelo y avise a su clínica.</p>
</body>
</html>`, documentTitle)

	attachment := resendAttachment{
		Filename: pdfFilename,
		Content:  base64.StdEncoding.EncodeToString(pdfBytes),
	}

	return m.sendWithAttachments(toEmail, subject, html, []resendAttachment{attachment}, "")
}

// PortalCodeEmail is the already-translated text of a patient portal sign-in
// code email (the caller resolves the i18n keys in the patient's language).
type PortalCodeEmail struct {
	Subject string
	Heading string
	Intro   string // e.g. "Use this code to sign in to the patient portal of Clínica X:"
	Code    string
	Expiry  string // e.g. "The code expires in 10 minutes and can be used only once."
	Ignore  string // e.g. "If you did not request it, ignore this message."
}

// SendPortalCode emails a one-time patient portal sign-in code. Every text is
// HTML-escaped: they carry the clinic's name.
func (m *Mailer) SendPortalCode(toEmail string, e PortalCodeEmail) error {
	esc := html.EscapeString
	body := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: sans-serif; max-width: 600px; margin: 0 auto; padding: 20px; color: #333;">
  <h2 style="color: #0d9488;">%s</h2>
  <p>%s</p>
  <p style="margin: 24px 0; font-size: 32px; font-weight: bold; letter-spacing: 8px; font-family: monospace;">%s</p>
  <p style="color: #666; font-size: 14px;">%s</p>
  <hr style="border: none; border-top: 1px solid #eee; margin: 24px 0;" />
  <p style="color: #999; font-size: 12px;">%s</p>
</body>
</html>`, esc(e.Heading), esc(e.Intro), esc(e.Code), esc(e.Expiry), esc(e.Ignore))

	return m.send(toEmail, e.Subject, body)
}

// PortalNoticeEmail is the already-translated text of a patient portal
// notice (an appointment request confirmed, rejected or expired).
type PortalNoticeEmail struct {
	Subject string
	Heading string
	Lines   []string // paragraphs
	Footer  string   // small print, e.g. how to reach the clinic
}

// SendPortalNotice emails a patient portal notice. Every text is HTML-escaped:
// they carry the clinic's, doctor's and patient's names.
func (m *Mailer) SendPortalNotice(toEmail string, e PortalNoticeEmail) error {
	esc := html.EscapeString
	var body bytes.Buffer
	for _, line := range e.Lines {
		if line == "" {
			continue
		}
		fmt.Fprintf(&body, "  <p>%s</p>\n", esc(line))
	}
	page := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: sans-serif; max-width: 600px; margin: 0 auto; padding: 20px; color: #333;">
  <h2 style="color: #0d9488;">%s</h2>
%s  <hr style="border: none; border-top: 1px solid #eee; margin: 24px 0;" />
  <p style="color: #999; font-size: 12px;">%s</p>
</body>
</html>`, esc(e.Heading), body.String(), esc(e.Footer))

	return m.send(toEmail, e.Subject, page)
}

// Attachment is a file attached to an email.
type Attachment struct {
	Filename string
	Content  []byte
}

// SriDocumentEmail is the already-translated text of the email that delivers
// an authorized comprobante electrónico (RIDE + authorized XML) to its buyer.
type SriDocumentEmail struct {
	Subject     string
	Heading     string
	Lines       []string // paragraphs
	Footer      string   // small print
	Attachments []Attachment
	// IdempotencyKey makes sending the same email again within 24 h safe: the
	// provider answers as the first time without delivering it twice. Optional.
	IdempotencyKey string
}

// SendSriDocument emails an authorized comprobante to its buyer. Every text is
// HTML-escaped: they carry the issuer's and buyer's names.
func (m *Mailer) SendSriDocument(toEmail string, e SriDocumentEmail) error {
	esc := html.EscapeString
	var body bytes.Buffer
	for _, line := range e.Lines {
		if line == "" {
			continue
		}
		fmt.Fprintf(&body, "  <p>%s</p>\n", esc(line))
	}
	page := fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="font-family: sans-serif; max-width: 600px; margin: 0 auto; padding: 20px; color: #333;">
  <h2 style="color: #0d9488;">%s</h2>
%s  <hr style="border: none; border-top: 1px solid #eee; margin: 24px 0;" />
  <p style="color: #999; font-size: 12px;">%s</p>
</body>
</html>`, esc(e.Heading), body.String(), esc(e.Footer))

	attachments := make([]resendAttachment, 0, len(e.Attachments))
	for _, a := range e.Attachments {
		attachments = append(attachments, resendAttachment{Filename: a.Filename, Content: base64.StdEncoding.EncodeToString(a.Content)})
	}
	return m.sendWithAttachments(toEmail, e.Subject, page, attachments, e.IdempotencyKey)
}
