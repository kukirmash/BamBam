package transport

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ------------------------------------------------------------------------------
// Serve запускает HTTP-сервер на локальном адресе и включает TLS при указании сертификата или ключа.
func Serve(auth AuthService, points PointService, routes RouteService, cert, tlsKey string) error {
	gin.SetMode(gin.ReleaseMode)
	server := http.Server{
		Addr:         "127.0.0.1:8080",
		Handler:      New(auth, points, routes),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	slog.Info("starting api", "addr", server.Addr, "tls", cert != "")
	if cert != "" || tlsKey != "" {
		return server.ListenAndServeTLS(cert, tlsKey)
	}
	return server.ListenAndServe()
}
