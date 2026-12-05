package logging

// Config controls a logger. The zero value logs INFO as plain JSON.
type Config struct {
	Service      string `env:"SERVICE_NAME" envDefault:"service"`
	Level        string `env:"LOG_LEVEL" envDefault:"info"`
	Format       Format `env:"LOG_FORMAT" envDefault:"json"`
	GCPProjectID string `env:"GCP_PROJECT_ID"`
}
