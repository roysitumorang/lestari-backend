// Package config reads runtime settings from environment variables.
package config

import (
	"errors"
	"net/mail"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/roysitumorang/lestari-backend/models"
)

type Config struct {
	Env             string        // "development" | "production"
	Addr            string        // listen address, e.g. ":8080"
	DatabaseURL     string        // DB_WRITE_URL (or DATABASE_URL): postgres://user:pass@host:5432/db?sslmode=disable
	DatabaseReadURL string        // DB_READ_URL: replica for reads; defaults to the write URL
	MaxConns        int32         // DB_MAX_CONNECTIONS per pool; 0 = pgx default
	JWTSecret       string        // HMAC secret for access tokens
	AccessTokenTTL  time.Duration // default 1h
	RefreshTokenTTL time.Duration // default 30 days
	CORSOrigins     []string      // allowed browser origins; empty = allow all
	UploadDir       string        // where uploaded files are stored
	PublicURL       string        // base URL used to build links to uploads, e.g. https://api.example.com
	APIPrefix       string        // default /api/v1
	Timezone        string        // database session time zone, default Asia/Jakarta
	BodyLimitMB     int
	// BranchesEnabled opens the endpoints for several branches (BRANCHES_ENABLED); a single shop leaves it off.
	BranchesEnabled bool
	// RegistrationEnabled opens the public sign-up of new stores (REGISTRATION_ENABLED). Turn it on to create the
	// owner account, then off again: while it is on, anyone who reaches the server can create a store.
	RegistrationEnabled bool
	// TrustedProxies lists reverse proxies whose ProxyHeader is believed: IPs, CIDR ranges and the keywords
	// loopback, private, linklocal and unix. Empty = ignore proxy headers and use the TCP peer address.
	TrustedProxies []string
	ProxyHeader    string // header carrying the client IP, default X-Forwarded-For
	// JobQueueDriver is where the background jobs wait: kafka (the default) or postgres (JOB_QUEUE_DRIVER)
	JobQueueDriver    string
	KafkaBrokers      []string // KAFKA_BROKERS, comma-separated
	KafkaConsumer     string   // KAFKA_CONSUMER: group (the default) or share
	KafkaShareWorkers string   // KAFKA_SHARE_WORKERS: 1 to 20, default 4
	KirimEmail        KirimEmail
	// ErrorReportEmail gets an email for every error of the server (ERROR_REPORT_EMAIL); empty = only the log
	ErrorReportEmail string
}

// KirimEmail is the account at KIRIM.EMAIL that sends the emails (KIRIMEMAIL_…). Without it they go to the log.
type KirimEmail struct {
	BaseURL,
	Username,
	Token,
	Domain,
	From,
	FromName string
}

// IsSet tells whether emails are really sent.
func (q KirimEmail) IsSet() bool { return q.Username != "" && q.Token != "" && q.Domain != "" }

func loadKirimEmail() KirimEmail {
	response := KirimEmail{
		BaseURL:  env("KIRIMEMAIL_BASE_URL", "https://smtp-app.kirim.email"),
		Username: env("KIRIMEMAIL_USERNAME", ""),
		Token:    env("KIRIMEMAIL_TOKEN", ""),
		Domain:   env("KIRIMEMAIL_DOMAIN", ""),
		FromName: env("KIRIMEMAIL_FROM_NAME", "Lestari"),
	}
	response.From = env("KIRIMEMAIL_FROM", "noreply@"+response.Domain)
	return response
}

func Load() Config {
	c := Config{
		Env:                 env("ENV", env("APP_ENV", "development")),
		Addr:                addr(),
		DatabaseURL:         env("DB_WRITE_URL", env("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/lestari?sslmode=disable")),
		MaxConns:            int32(atoi(env("DB_MAX_CONNECTIONS", "0"), 0)), //nolint:gosec // small configured number
		JWTSecret:           env("JWT_SECRET", "change-me-in-production"),
		AccessTokenTTL:      dur("ACCESS_TOKEN_TTL", time.Hour),
		RefreshTokenTTL:     dur("REFRESH_TOKEN_TTL", 30*24*time.Hour),
		UploadDir:           env("UPLOAD_DIR", "./storage/uploads"),
		PublicURL:           strings.TrimRight(env("PUBLIC_URL", "http://localhost:8080"), "/"),
		APIPrefix:           env("API_PREFIX", "/api/v1"),
		Timezone:            env("APP_TIMEZONE", "Asia/Jakarta"),
		BodyLimitMB:         atoi(env("BODY_LIMIT_MB", "20"), 20),
		BranchesEnabled:     flag(env("BRANCHES_ENABLED", "0")),
		RegistrationEnabled: flag(env("REGISTRATION_ENABLED", "0")),
		ProxyHeader:         env("PROXY_HEADER", "X-Forwarded-For"),
	}
	// Default: trust a reverse proxy on the same machine (nginx → 127.0.0.1:8080). "none" disables.
	if tp := strings.TrimSpace(env("TRUSTED_PROXIES", "loopback")); !strings.EqualFold(tp, "none") {
		c.TrustedProxies = list(tp)
	}
	c.DatabaseReadURL = env("DB_READ_URL", c.DatabaseURL)
	c.CORSOrigins = list(os.Getenv("CORS_ORIGINS"))
	c.JobQueueDriver = env("JOB_QUEUE_DRIVER", models.JobQueueDriverKafka)
	c.KafkaBrokers = list(os.Getenv("KAFKA_BROKERS"))
	c.KafkaConsumer = env("KAFKA_CONSUMER", models.KafkaConsumerGroup)
	c.KafkaShareWorkers = os.Getenv("KAFKA_SHARE_WORKERS")
	c.KirimEmail = loadKirimEmail()
	c.ErrorReportEmail = strings.TrimSpace(env("ERROR_REPORT_EMAIL", ""))
	return c
}

// addr is the listen address from APP_ADDR: ":8080" (the default), "127.0.0.1:8080", or just the port "8080".
func addr() string {
	value := strings.TrimSpace(env("APP_ADDR", ":8080"))
	if !strings.Contains(value, ":") {
		return ":" + value
	}
	return value
}

// list splits a comma-separated value, dropping blanks.
func list(v string) []string {
	var out []string
	for s := range strings.SplitSeq(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// flag reads a yes/no setting: 1, true, yes and on are yes.
func flag(v string) bool {
	return slices.Contains([]string{"1", "true", "yes", "on"}, strings.ToLower(strings.TrimSpace(v)))
}

func (c Config) IsProduction() bool { return c.Env == "production" }

// minJWTSecretLength is the output size of SHA-256: a shorter HMAC-SHA256 key weakens the signature (RFC 7518 §3.2).
const minJWTSecretLength = 32

// validateEmail refuses half an account at KIRIM.EMAIL, and error reports that could not be sent.
func (c Config) validateEmail() error {
	account := c.KirimEmail
	if !account.IsSet() && (account.Username != "" || account.Token != "" || account.Domain != "") {
		return errors.New("KIRIMEMAIL_USERNAME, KIRIMEMAIL_TOKEN and KIRIMEMAIL_DOMAIN belong together: set all three, or none")
	}
	if account.IsSet() {
		if _, err := mail.ParseAddress(account.From); err != nil {
			return errors.New("KIRIMEMAIL_FROM is not an email address")
		}
	}
	if c.ErrorReportEmail == "" {
		return nil
	}
	if _, err := mail.ParseAddress(c.ErrorReportEmail); err != nil {
		return errors.New("ERROR_REPORT_EMAIL is not an email address")
	}
	if !account.IsSet() {
		return errors.New("ERROR_REPORT_EMAIL needs KIRIMEMAIL_USERNAME, KIRIMEMAIL_TOKEN and KIRIMEMAIL_DOMAIN to send the reports")
	}
	return nil
}

// Validate refuses settings that cannot work, and those that are unsafe to serve in production: whoever knows
// JWT_SECRET can sign in as any user, so a published placeholder ("change-me…") or a short secret must never sign
// tokens there.
func (c Config) Validate() error {
	if err := errors.Join(c.validateEmail(), c.validateKafka()); err != nil {
		return err
	}
	if !c.IsProduction() {
		return nil
	}
	secret := strings.TrimSpace(c.JWTSecret)
	if strings.HasPrefix(strings.ToLower(secret), "change-me") {
		return errors.New("JWT_SECRET is not set or still a placeholder: generate one with openssl rand -hex 32")
	}
	if len(secret) < minJWTSecretLength {
		return errors.New("JWT_SECRET is too short, use at least 32 characters: generate one with openssl rand -hex 32")
	}
	return nil
}

func env(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func dur(k string, def time.Duration) time.Duration {
	if v := os.Getenv(k); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func atoi(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}
