package service

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"bambam/internal/domain/booking"
)

// ------------------------------------------------------------------------------
// DispatchRepository разделяет доставку в кабинет и повторяемую попытку внешней отправки.
type DispatchRepository interface {
	Dispatch(context.Context, string) error
	Claim(context.Context) (booking.Delivery, bool, error)
	Delivered(context.Context, string) error
}

// ------------------------------------------------------------------------------
// RunDispatcher выполняет задания без открытой сессии получателя.
func RunDispatcher(ctx context.Context, r DispatchRepository, contact, endpoint string) {
	if contact == "" {
		contact = "Связь с бюро через личный кабинет."
	}
	if endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" {
			slog.Error("notification webhook requires HTTPS")
		} else {
			go deliver(ctx, r, endpoint)
		}
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if err := r.Dispatch(ctx, contact); err != nil && ctx.Err() == nil {
			slog.Error("notification dispatch failed", "type", "database")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ------------------------------------------------------------------------------
// deliver не передаёт уведомления на адрес переадресации и повторяет сбои через очередь.
func deliver(ctx context.Context, r DispatchRepository, endpoint string) {
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for ctx.Err() == nil {
		item, ok, err := r.Claim(ctx)
		if err != nil || !ok {
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				continue
			}
		}
		payload, err := json.Marshal(item)
		if err != nil {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(payload))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", item.EventKey)
		res, err := client.Do(req)
		if err != nil {
			slog.Warn("notification delivery failed")
			continue
		}
		res.Body.Close()
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			if err = r.Delivered(ctx, item.EventKey); err != nil {
				slog.Warn("notification acknowledgement failed")
			}
		}
	}
}
