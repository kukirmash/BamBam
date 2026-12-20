package main

import (
	"context"
	"log/slog"
	"os"

	"bambam/internal/config"
	"bambam/internal/repository"
	"bambam/internal/service"
	"bambam/internal/token"
	"bambam/internal/transport"
)

// ------------------------------------------------------------------------------
// main настраивает журнал и завершает процесс с кодом 1 при ошибке запуска.
func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("startup failed", "error", err)
		os.Exit(1)
	}
}

// ------------------------------------------------------------------------------
// run собирает зависимости, запускает API или команду CLI и закрывает пул соединений при выходе.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	db, err := repository.Open(cfg.DSN)
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()

	repo := repository.NewAuthRepository(db)
	tokens, err := token.NewJWTManager(cfg.JWTSecret)
	if err != nil {
		return err
	}
	auth, err := service.NewAuthService(repo, tokens, cfg.PassportKey)
	if err != nil {
		return err
	}

	if len(os.Args) > 1 {
		return transport.RunCommand(context.Background(), auth, os.Args[1], os.Stdin)
	}
	bookings := repository.NewBookingRepository(db)
	billing := service.NewBookingService(bookings, auth)
	if cfg.BankKey != "" {
		billing.ManualBank()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go service.RunDispatcher(ctx, bookings, cfg.BureauContact, cfg.NotificationWebhook)
	services := transport.Services{
		Reports:   service.NewReportService(repository.NewReportRepository(db)),
		Auth:      auth,
		Points:    service.NewPointService(repository.NewPointRepository(db)),
		Routes:    service.NewRouteService(repository.NewRouteRepository(db)),
		Buses:     service.NewBusService(repository.NewBusRepository(db)),
		Tours:     service.NewTourService(repository.NewTourRepository(db)),
		Uploads:   service.NewUploadService(repository.NewUploadRepository(db)),
		Reviews:   service.NewReviewService(repository.NewReviewRepository(db)),
		Bookings:  billing,
		BankKey:   cfg.BankKey,
		Incidents: service.NewIncidentService(repository.NewIncidentRepository(db)),
	}
	return transport.Serve(services, cfg.TLSCert, cfg.TLSKey)
}
