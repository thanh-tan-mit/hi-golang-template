package httpserver

import "time"

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 64 << 10
	checkTimeout      = 2 * time.Second

	componentName = "http"

	PathLive  = "/livez"
	PathReady = "/readyz"
)
