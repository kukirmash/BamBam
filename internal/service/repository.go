package service

import (
	"context"

	"bambam/internal/model"
)

// ------------------------------------------------------------------------------
// AuthRepository описывает операции хранения, необходимые сервису авторизации.
type AuthRepository interface {
	CreateClient(context.Context, model.Client) error
	CreateAdmin(context.Context, model.Admin) error
	CreateGuide(context.Context, model.Guide) error
	CreateDriver(context.Context, model.Driver) error
	ByPhone(ctx context.Context, phone string) (model.User, error)
	BySession(ctx context.Context, id, subject string) (model.User, error)
	Start(context.Context, *model.Session) error
	Rotate(ctx context.Context, id, oldID, newID string) error
	End(ctx context.Context, id string) error
}
