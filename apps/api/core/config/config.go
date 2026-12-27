// Package config is the catalog of the API's environment variables: every
// variable the API reads is a field of Config, with its type and default.
// Read them through Get, never os.Getenv.
//
// Load runs once in cmd/main.go and stops the API when a required variable is
// missing or a value doesn't parse. Get parses the environment on every call
// (microseconds) instead of caching, so tests can change variables with
// t.Setenv.
package config

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	// Server
	GinMode      string `env:"GIN_MODE"`
	Port         string `env:"PORT" envDefault:"8080"` // read by gin itself (r.Run)
	HTTPSEnabled bool   `env:"HTTPS_ENABLED"`
	// Comma-separated IPs or CIDRs; empty means the defaults, "none" trusts no proxy.
	TrustedProxies string `env:"TRUSTED_PROXIES"`
	TZ             string `env:"TZ"`

	// Database
	DBHost       string `env:"DB_HOST,required,notEmpty"`
	DBPort       string `env:"DB_PORT,required,notEmpty"`
	DBUser       string `env:"DB_USER,required,notEmpty"`
	DBPassword   string `env:"DB_PASSWORD,required,notEmpty"`
	DBName       string `env:"DB_NAME,required,notEmpty"`
	DBSSLMode    string `env:"DB_SSL_MODE" envDefault:"disable"`
	DBRootName   string `env:"DB_ROOT_NAME" envDefault:"postgres"`
	TenantDBMode string `env:"TENANTDB_MODE" envDefault:"warn"`
	// Connection pool shared by the HTTP handlers and the RabbitMQ workers.
	// Keep DBMaxOpenConns under the server's connection limit (DO managed
	// Postgres allows few); 0 or less means unlimited (database/sql).
	DBMaxOpenConns    int           `env:"DB_MAX_OPEN_CONNS" envDefault:"25"`
	DBMaxIdleConns    int           `env:"DB_MAX_IDLE_CONNS" envDefault:"10"`
	DBConnMaxLifetime time.Duration `env:"DB_CONN_MAX_LIFETIME" envDefault:"30m"`

	// Observability
	// Requests slower than this (milliseconds) are logged at Warn.
	SlowRequestMS int `env:"SLOW_REQUEST_MS" envDefault:"1000"`
	// Bearer token for GET /metrics (Prometheus). Unset: the endpoint doesn't exist.
	MetricsToken string `env:"METRICS_TOKEN"`

	// Auth
	AuthKey        string `env:"AUTH_KEY,required,notEmpty"`
	AuthExp        int64  `env:"AUTH_EXP,required,notEmpty"`       // access token, minutes
	AuthRefreshExp int64  `env:"AUTH_REFRESH_EXP" envDefault:"30"` // refresh token, days
	// Account lockout: this many consecutive wrong passwords (login, change
	// password, change email) lock the account for AuthLockoutMinutes.
	// 0 or less disables it.
	AuthLockoutMaxAttempts int `env:"AUTH_LOCKOUT_MAX_ATTEMPTS" envDefault:"5"`
	AuthLockoutMinutes     int `env:"AUTH_LOCKOUT_MINUTES" envDefault:"15"`

	// Encryption keys (32 bytes, base64). core/secretbox reads them by name.
	// SIGNATURE_ENCRYPTION_KEY is required in release; outside it a dev key is used.
	SignatureEncryptionKey  string `env:"SIGNATURE_ENCRYPTION_KEY"`
	AttachmentEncryptionKey string `env:"ATTACHMENT_ENCRYPTION_KEY"` // unset: attachments disabled
	WhatsAppEncryptionKey   string `env:"WHATSAPP_ENCRYPTION_KEY"`   // unset: SIGNATURE_ENCRYPTION_KEY
	TwoFactorEncryptionKey  string `env:"TWO_FACTOR_ENCRYPTION_KEY"` // users' TOTP secrets; unset: SIGNATURE_ENCRYPTION_KEY
	AIEncryptionKey         string `env:"AI_ENCRYPTION_KEY"`         // unset: AI keys can't be saved in backoffice (env key still works)

	// RabbitMQ
	RabbitMQUser     string `env:"RABBITMQ_USER" envDefault:"guest"`
	RabbitMQPassword string `env:"RABBITMQ_PASSWORD" envDefault:"guest"`
	RabbitMQHost     string `env:"RABBITMQ_HOST" envDefault:"rabbitmq"`
	RabbitMQPort     string `env:"RABBITMQ_PORT" envDefault:"5672"`

	// Internal services
	GotenbergURL        string `env:"GOTENBERG_URL" envDefault:"http://gotenberg:3000"`
	SRISignerServiceURL string `env:"SRI_SIGNER_SERVICE_URL" envDefault:"http://sri-xml-signer:9000"`
	ICD11APIURL         string `env:"ICD11_API_URL" envDefault:"http://icd-api:80"`
	ICD11Release        string `env:"ICD11_RELEASE" envDefault:"2026-01"`
	ICD11Language       string `env:"ICD11_LANGUAGE" envDefault:"es"`

	// SRIEnv is the SRI ambiente a NEW tenant starts in ("test"/"1" pruebas,
	// "prod"/"2" producción; tenant_models.DefaultSriEnvironment). Each tenant
	// then has its own, changed only from the backoffice, and each document
	// keeps the one it was created in (docs/adr/0006-ambiente-sri-por-tenant.md).
	SRIEnv string `env:"SRI_ENV"`
	// RUC of the company that provides the invoicing system (ficha técnica
	// v2.34, Anexo 26, Res. NAC-DGERCGC26-00000027): set, every factura, nota
	// de crédito and nota de débito carries it in infoAdicional ("RUC
	// Proveedor") and on its RIDE. Empty: not sent. When set it must be a RUC
	// (13 digits ending in 001) or the API refuses to start.
	SRIProviderRUC string `env:"SRI_PROVIDER_RUC"`
	// How many comprobantes of each kind (factura, nota de crédito, nota de
	// débito) one API instance processes at once, 1 to MaxSRIConcurrency. Each
	// one in flight may hold a connection of the pool (DBMaxOpenConns).
	SRIConcurrency int `env:"SRI_CONCURRENCY" envDefault:"1"`

	// Public URL of the web app (links in emails, redirects, TV display).
	// Required in release; in dev it defaults to the compose web port.
	AppURL string `env:"APP_URL"`

	// Public URL of the patient portal (apps/portal); the clinic's link is
	// PORTAL_URL/<slug>. Also a CORS origin. In dev it defaults to the compose
	// portal port; unset in release, the portal link is empty.
	PortalURL string `env:"PORTAL_URL"`
	// Public URL of the backoffice (apps/backoffice). Its host is the WebAuthn
	// relying party of backoffice passkeys (changing it voids them). In dev it
	// defaults to the compose backoffice port; unset in release, backoffice
	// passkeys are unavailable (TOTP still works).
	BackofficeURL string `env:"BACKOFFICE_URL"`
	// Cloudflare Turnstile secret for the portal sign-in captcha (unset: no
	// captcha, e.g. dev and tests).
	TurnstileSecretKey string `env:"TURNSTILE_SECRET_KEY"`
	// Portal sign-in codes sent per day across every clinic (cost ceiling).
	PortalMaxCodesPerDay int `env:"PORTAL_MAX_CODES_PER_DAY" envDefault:"500"`

	// Google Calendar (unset: integration disabled)
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID"`
	GoogleClientSecret string `env:"GOOGLE_CLIENT_SECRET"`
	GoogleRedirectURL  string `env:"GOOGLE_REDIRECT_URL"`

	// Email
	ResendAPIKey     string `env:"RESEND_API_KEY"`
	SMTPFrom         string `env:"SMTP_FROM" envDefault:"noreply@pengistudio.com"`
	SMTPFromName     string `env:"SMTP_FROM_NAME" envDefault:"Gentoo"`
	ContactEmail     string `env:"CONTACT_EMAIL" envDefault:"pengiservicios@gmail.com"`
	ContactRateLimit int    `env:"CONTACT_RATE_LIMIT" envDefault:"3"` // per IP per hour

	// dLocal Go payments ("production" uses the live API, anything else sandbox)
	DLocalEnv             string `env:"DLOCAL_ENV"`
	DLocalAPIKey          string `env:"DLOCAL_API_KEY"`
	DLocalSecret          string `env:"DLOCAL_SECRET"`
	DLocalNotificationURL string `env:"DLOCAL_NOTIFICATION_URL"`

	// Meta / WhatsApp (unset: WhatsApp disabled)
	MetaAppID                  string `env:"META_APP_ID"`
	MetaAppSecret              string `env:"META_APP_SECRET"`
	MetaESConfigID             string `env:"META_ES_CONFIG_ID"`
	WhatsAppGraphVersion       string `env:"WHATSAPP_GRAPH_VERSION"`
	WhatsAppWebhookVerifyToken string `env:"WHATSAPP_WEBHOOK_VERIFY_TOKEN"`

	// AI (core/ai): OpenAI-compatible inference API, DigitalOcean by default.
	// These are the defaults: backoffice can override base URL, key, model
	// and reasoning effort per function (features/ai/services settings), so
	// the provider changes without touching the env. With no key in either
	// place a function answers "not configured".
	AIAPIKey              string `env:"AI_API_KEY"`
	AIBaseURL             string `env:"AI_BASE_URL" envDefault:"https://inference.do-ai.run/v1"`
	AIDefaultSummaryModel string `env:"AI_DEFAULT_SUMMARY_MODEL" envDefault:"openai-gpt-oss-120b"`
	// Default model of the consultation scribe; empty = the summary's.
	AIDefaultScribeModel string `env:"AI_DEFAULT_SCRIBE_MODEL"`
	// Optional reasoning_effort sent with every request (e.g. "none" for local
	// Qwen3.5 on Ollama); empty = not sent.
	AIReasoningEffort string `env:"AI_REASONING_EFFORT"`

	// Read only by committed code migrations, which can't be edited
	// (docs/backend/api-code-migration.md): they still call os.Getenv.
	AllowedOrigins          string `env:"ALLOWED_ORIGINS"`
	BackofficeAdminPassword string `env:"BACKOFFICE_ADMIN_PASSWORD"`
}

// IsRelease reports whether the API runs in production mode (GIN_MODE=release).
func (c Config) IsRelease() bool { return c.GinMode == "release" }

// MinReleaseAuthKeyLen is the shortest AUTH_KEY (the HS256 JWT secret) Load
// accepts in release: 32 bytes, the HMAC-SHA256 block of entropy. Dev and
// tests keep short keys.
const MinReleaseAuthKeyLen = 32

// MaxSRIConcurrency is the highest SRI_CONCURRENCY Load accepts. There are three
// kinds, so it means up to 30 documents in flight: past the default pool (25).
const MaxSRIConcurrency = 10

// devAppURL is the web app in docker-compose.dev.yaml (host port 3000).
const devAppURL = "http://localhost:3000"

// devPortalURL is the patient portal in docker-compose.dev.yaml (host port 3002).
const devPortalURL = "http://localhost:3002"

// devBackofficeURL is the backoffice in docker-compose.dev.yaml (host port 3001).
const devBackofficeURL = "http://localhost:3001"

// Get returns the current configuration. Values that fail to parse are left
// at their zero value; Load has already rejected them at startup.
func Get() Config {
	cfg, _ := parse()
	return cfg
}

func parse() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	cfg.AppURL = strings.TrimSpace(cfg.AppURL)
	if cfg.AppURL == "" && !cfg.IsRelease() {
		cfg.AppURL = devAppURL
	}
	cfg.SRIProviderRUC = strings.TrimSpace(cfg.SRIProviderRUC)
	cfg.PortalURL = strings.TrimRight(strings.TrimSpace(cfg.PortalURL), "/")
	if cfg.PortalURL == "" && !cfg.IsRelease() {
		cfg.PortalURL = devPortalURL
	}
	cfg.BackofficeURL = strings.TrimRight(strings.TrimSpace(cfg.BackofficeURL), "/")
	if cfg.BackofficeURL == "" && !cfg.IsRelease() {
		cfg.BackofficeURL = devBackofficeURL
	}
	return cfg, err
}

// Load parses and validates the environment: required variables, values that
// don't parse, and the variables only release requires.
func Load() (Config, error) {
	cfg, err := parse()
	errs, reported := envErrors(err)
	if cfg.AppURL == "" {
		errs = append(errs, errors.New(`env: "APP_URL" is required with GIN_MODE=release`))
	}
	if cfg.AuthExp <= 0 && !reported["AUTH_EXP"] {
		errs = append(errs, errors.New(`env: "AUTH_EXP" must be a positive number of minutes`))
	}
	if cfg.IsRelease() && cfg.AuthKey != "" && len(cfg.AuthKey) < MinReleaseAuthKeyLen {
		errs = append(errs, fmt.Errorf(`env: "AUTH_KEY" must be at least %d characters with GIN_MODE=release`, MinReleaseAuthKeyLen))
	}
	if cfg.IsRelease() && strings.TrimSpace(cfg.SignatureEncryptionKey) == "" {
		errs = append(errs, errors.New(`env: "SIGNATURE_ENCRYPTION_KEY" is required with GIN_MODE=release`))
	}
	if cfg.SRIProviderRUC != "" && !rucPattern.MatchString(cfg.SRIProviderRUC) {
		errs = append(errs, errors.New(`env: "SRI_PROVIDER_RUC" must be a RUC: 13 digits ending in 001 (or empty)`))
	}
	if (cfg.SRIConcurrency < 1 || cfg.SRIConcurrency > MaxSRIConcurrency) && !reported["SRI_CONCURRENCY"] {
		errs = append(errs, fmt.Errorf(`env: "SRI_CONCURRENCY" must be between 1 and %d`, MaxSRIConcurrency))
	}
	return cfg, errors.Join(errs...)
}

// rucPattern is the SRI numeroRuc (XSD pattern [0-9]{10}001).
var rucPattern = regexp.MustCompile(`^[0-9]{10}001$`)

// ValidRUC reports whether s has the shape of a RUC (13 digits ending in 001).
// It doesn't check the verifier digit.
func ValidRUC(s string) bool { return rucPattern.MatchString(s) }

// envErrors splits a parse error into one error per variable, named by the
// variable rather than the struct field, and reports which variables failed.
func envErrors(err error) ([]error, map[string]bool) {
	reported := map[string]bool{}
	var agg env.AggregateError
	if !errors.As(err, &agg) {
		if err != nil {
			return []error{err}, reported
		}
		return nil, reported
	}
	fields := reflect.TypeOf(Config{})
	errs := make([]error, 0, len(agg.Errors))
	for _, e := range agg.Errors {
		var name string
		var parseErr env.ParseError
		var requiredErr env.VarIsNotSetError
		var emptyErr env.EmptyVarError
		switch {
		case errors.As(e, &parseErr):
			if f, ok := fields.FieldByName(parseErr.Name); ok {
				name = strings.Split(f.Tag.Get("env"), ",")[0]
				e = fmt.Errorf("env: %q is not a valid %s: %w", name, parseErr.Type, parseErr.Err)
			}
		case errors.As(e, &requiredErr):
			name = requiredErr.Key
		case errors.As(e, &emptyErr):
			name = emptyErr.Key
		}
		reported[name] = true
		errs = append(errs, e)
	}
	return errs, reported
}
