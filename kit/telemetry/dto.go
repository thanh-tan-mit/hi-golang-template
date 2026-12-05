package telemetry

// Config of tracing. Spans are exported only when Endpoint is set.
type Config struct {
	Service     string  `env:"SERVICE_NAME" envDefault:"service"`
	Endpoint    string  `env:"OTEL_EXPORTER_OTLP_ENDPOINT"`
	SampleRatio float64 `env:"OTEL_SAMPLE_RATIO" envDefault:"0.1"`
}
