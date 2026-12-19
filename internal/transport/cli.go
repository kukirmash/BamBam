package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"

	"bambam/internal/service"
)

// ------------------------------------------------------------------------------
// AdminCreator описывает операцию создания администратора для CLI.
type AdminCreator interface {
	CreateAdmin(context.Context, service.Account) error
}

// ------------------------------------------------------------------------------
// RunCommand читает данные администратора из входного потока и выполняет команду create-admin.
func RunCommand(ctx context.Context, auth AdminCreator, command string, input io.Reader) error {
	if command != "create-admin" {
		return errors.New("unknown command")
	}
	var account service.Account
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&account) != nil {
		return errors.New("expected account JSON on stdin")
	}
	err := auth.CreateAdmin(ctx, account)
	if err != nil && !errors.Is(err, service.ErrInvalid) && !errors.Is(err, service.ErrConflict) {
		return errors.New("cannot create admin, check migrations")
	}
	if err == nil {
		slog.Info("admin created")
	}
	return err
}
