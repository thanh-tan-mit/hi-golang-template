// Package config is the only place that reads the process environment.
package config

import (
	"errors"
	"strings"
	"time"

	kitconfig "github.com/thanh-tan-mit/hi-golang-template/kit/config"
	"github.com/thanh-tan-mit/hi-golang-template/service/internal/marketrate/constants"
)

// Settings is the process configuration. Secrets have no defaults.
type Settings struct {
	ServiceName string `env:"SERVICE_NAME" envDefault:"orders"`
	HTTPAddress string `env:"HTTP_ADDRESS" envDefault:":8080"`
	LogLevel    string `env:"LOG_LEVEL" envDefault:"info"`
	// ShutdownTimeout stops the process. The worker also requires it to be
	// longer than one outbox publish plus the mark and the release that follow
	// cancellation. The default 25s covers the 20s budget and leaves 5s.
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"25s"`

	MySQLDSN string `env:"MYSQL_DSN,required,notEmpty"`

	JWTIssuer     string `env:"JWT_ISSUER,required,notEmpty"`
	JWTAudience   string `env:"JWT_AUDIENCE,required,notEmpty"`
	JWTHMACSecret string `env:"JWT_HMAC_SECRET,required,notEmpty"`
	JWTKeyID      string `env:"JWT_KEY_ID,required,notEmpty"`

	OIDCIssuer   string `env:"OIDC_ISSUER"`
	OIDCAudience string `env:"OIDC_AUDIENCE"`
	// OIDCGrants maps allow-listed identities to scopes and roles. Example:
	// email=alice@example.com,scopes=orders:read|orders:write,roles=customer
	// Separate grants with ';'.
	OIDCGrants string `env:"OIDC_GRANTS"`

	APIKeyID     string   `env:"API_KEY_ID,required,notEmpty"`
	APIKeySecret string   `env:"API_KEY_SECRET,required,notEmpty"`
	APIKeyOwner  string   `env:"API_KEY_OWNER,required,notEmpty"`
	APIKeyScopes []string `env:"API_KEY_SCOPES,required,notEmpty" envSeparator:","`
	APIKeyRoles  []string `env:"API_KEY_ROLES" envSeparator:","`

	WebhookKeyID    string `env:"WEBHOOK_KEY_ID,required,notEmpty"`
	WebhookSecret   string `env:"WEBHOOK_SECRET,required,notEmpty"`
	WebhookAudience string `env:"WEBHOOK_AUDIENCE,required,notEmpty"`

	RateTimeout       time.Duration `env:"RATE_TIMEOUT" envDefault:"5s"`
	RateCacheTTL      time.Duration `env:"RATE_CACHE_TTL" envDefault:"30s"`
	RateProviderOrder []string      `env:"RATE_PROVIDER_ORDER" envSeparator:"," envDefault:"erapi,frankfurter,coinbase"`

	IdempotencyTTL time.Duration `env:"IDEMPOTENCY_TTL" envDefault:"24h"`

	RateLimitPerSecond float64  `env:"RATE_LIMIT_RPS"`
	RateLimitBurst     int      `env:"RATE_LIMIT_BURST"`
	TrustedProxyCIDRs  []string `env:"TRUSTED_PROXY_CIDRS" envSeparator:","`

	OTLPEndpoint string  `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
	SampleRatio  float64 `env:"OTEL_SAMPLE_RATIO" envDefault:"0.1"`
}

// Load reads the process environment.
func Load() (Settings, error) {
	return kitconfig.Load[Settings]()
}

// LoadFrom reads vars. Tests use it.
func LoadFrom(vars map[string]string) (Settings, error) {
	return kitconfig.LoadFrom[Settings](vars)
}

// Validate rejects missing secrets and unsafe combinations.
func (s *Settings) applyDefaults() {
	if s.RateLimitPerSecond == 0 {
		s.RateLimitPerSecond = DefaultRateLimitRPS
	}
	if s.RateLimitBurst == 0 {
		s.RateLimitBurst = DefaultRateLimitBurst
	}
}

func (s *Settings) Validate() error {
	s.applyDefaults()
	if s.RateLimitPerSecond <= 0 || s.RateLimitBurst <= 0 {
		return errors.New("RATE_LIMIT_RPS and RATE_LIMIT_BURST must be positive")
	}
	if len(s.JWTHMACSecret) < 32 {
		return errors.New("JWT_HMAC_SECRET must be at least 32 bytes")
	}
	if len(s.APIKeySecret) < 32 || strings.Contains(s.APIKeyID, ".") {
		return errors.New("API_KEY_SECRET must be at least 32 bytes and API_KEY_ID must not contain '.'")
	}
	if len(s.WebhookSecret) < 32 {
		return errors.New("WEBHOOK_SECRET must be at least 32 bytes")
	}
	if s.OIDCIssuer != "" && s.OIDCAudience == "" {
		return errors.New("OIDC_AUDIENCE is required when OIDC_ISSUER is set")
	}
	if s.OIDCIssuer != "" {
		grants, err := ParseOIDCGrants(s.OIDCGrants)
		if err != nil || len(grants) == 0 {
			return errors.New("OIDC_GRANTS is required when OIDC_ISSUER is set")
		}
	}
	if s.SampleRatio < 0 || s.SampleRatio > 1 {
		return errors.New("OTEL_SAMPLE_RATIO must be between 0 and 1")
	}
	for _, name := range s.RateProviderOrder {
		switch name {
		case constants.ProviderCoinbase, constants.ProviderERAPI, constants.ProviderFrankfurter:
		default:
			return errors.New("RATE_PROVIDER_ORDER contains an unknown provider")
		}
	}
	return nil
}
