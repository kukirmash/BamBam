package repository

import (
	"context"
	"errors"

	"bambam/internal/domain/identity"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// AuthRepository управляет хранением учётных записей, профилей и сессий через GORM.
type AuthRepository struct {
	db *gorm.DB
}

// ------------------------------------------------------------------------------
// NewAuthRepository создаёт репозиторий на основе открытого подключения к базе данных.
func NewAuthRepository(db *gorm.DB) *AuthRepository {
	return &AuthRepository{db}
}

// ------------------------------------------------------------------------------
// CreateClient сохраняет учётную запись клиента и зашифрованные паспортные данные.
func (r *AuthRepository) CreateClient(ctx context.Context, c identity.Client) error {
	return r.create(ctx, c.User, "clients", map[string]any{
		"passport_series": c.PassportSeries, "passport_number": c.PassportNumber,
	})
}

// ------------------------------------------------------------------------------
// CreateAdmin создаёт учётную запись и связанный с ней профиль администратора.
func (r *AuthRepository) CreateAdmin(ctx context.Context, a identity.Admin) error {
	return r.create(ctx, a.User, "admins", map[string]any{})
}

// ------------------------------------------------------------------------------
// CreateGuide сохраняет учётную запись гида, его доступность и часовую ставку.
func (r *AuthRepository) CreateGuide(ctx context.Context, g identity.Guide) error {
	return r.create(ctx, g.User, "guides", map[string]any{
		"available": g.Available, "hourly_rate": g.HourlyRate,
	})
}

// ------------------------------------------------------------------------------
// CreateDriver сохраняет учётную запись водителя, его доступность и часовую ставку.
func (r *AuthRepository) CreateDriver(ctx context.Context, d identity.Driver) error {
	return r.create(ctx, d.User, "drivers", map[string]any{
		"available": d.Available, "hourly_rate": d.HourlyRate,
	})
}

// ------------------------------------------------------------------------------
// create записывает пользователя и профиль в одной транзакции с общим идентификатором.
func (r *AuthRepository) create(ctx context.Context, u identity.User, table string, fields map[string]any) error {
	fields["user_id"] = u.ID
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := tx.Create(&u).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return identity.ErrConflict
		}
		if err != nil {
			return err
		}
		return tx.Table(table).Create(fields).Error
	})
}

// ------------------------------------------------------------------------------
// user загружает одного пользователя и преобразует ошибку отсутствия записи в identity.ErrNotFound.
func user(q *gorm.DB) (identity.User, error) {
	var u identity.User
	err := q.Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = identity.ErrNotFound
	}
	return u, err
}

// ------------------------------------------------------------------------------
// ByPhone ищет учётную запись по номеру телефона для проверки пароля.
func (r *AuthRepository) ByPhone(ctx context.Context, phone string) (identity.User, error) {
	return user(r.db.WithContext(ctx).Where("deleted_at IS NULL AND phone = ?", phone))
}

// ------------------------------------------------------------------------------
// BySession возвращает пользователя, если указанная сессия принадлежит ему и ещё действует.
func (r *AuthRepository) BySession(ctx context.Context, id, userID uuid.UUID) (identity.User, error) {
	return user(r.db.WithContext(ctx).Select("users.*, EXISTS (SELECT 1 FROM staff_passports WHERE user_id = users.id) AS has_passport").
		Joins("JOIN sessions ON sessions.user_id = users.id").
		Where("users.deleted_at IS NULL AND sessions.id = ? AND users.id = ? AND sessions.expires_at > now()", id, userID))
}

// ------------------------------------------------------------------------------
// Start сохраняет новую сессию после успешного входа.
func (r *AuthRepository) Start(ctx context.Context, s *identity.Session) error {
	return r.db.WithContext(ctx).Create(s).Error
}

// ------------------------------------------------------------------------------
// changed проверяет результат обновления и возвращает identity.ErrNotFound, если ни одна строка не изменилась.
func changed(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return identity.ErrNotFound
	}
	return nil
}

// ------------------------------------------------------------------------------
// Rotate заменяет идентификатор refresh-токена, только если прежний ещё действует.
func (r *AuthRepository) Rotate(ctx context.Context, id, oldID, newID uuid.UUID) error {
	return changed(r.db.WithContext(ctx).Model(&identity.Session{}).
		Where("id = ? AND refresh_id = ? AND expires_at > now()", id, oldID).
		Update("refresh_id", newID))
}

// ------------------------------------------------------------------------------
// End удаляет сессию, чтобы отозвать все выданные в ней токены.
func (r *AuthRepository) End(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&identity.Session{}).Error
}

// ------------------------------------------------------------------------------
// EditProfile блокирует запись на время изменения, сохраняя снимки договоров.
func (r *AuthRepository) EditProfile(ctx context.Context, id uuid.UUID, apply func(*identity.Client) error) (identity.User, error) {
	var c identity.Client
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		u, err := user(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND role=? AND deleted_at IS NULL", id, identity.RoleClient))
		if err != nil {
			return err
		}
		c.User = u
		if err = apply(&c); err != nil {
			return err
		}
		err = tx.Model(&c.User).Select("FirstName", "LastName", "MiddleName", "BirthDate", "Phone", "Email").Updates(&c.User).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return identity.ErrConflict
		}
		if err != nil || c.PassportSeries == nil {
			return err
		}
		return tx.Table("clients").Where("user_id=?", id).Updates(map[string]any{"passport_series": c.PassportSeries, "passport_number": c.PassportNumber}).Error
	})
	return c.User, err
}

// ------------------------------------------------------------------------------
// EditStaffProfile сохраняет контакты и зашифрованную пару в одной транзакции.
func (r *AuthRepository) EditStaffProfile(ctx context.Context, u identity.User, phone, email *string, series, number []byte) (identity.User, error) {
	var updated identity.User
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		updated, err = user(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND role=? AND deleted_at IS NULL", u.ID, u.Role))
		if err != nil {
			return err
		}
		updated.HasPassport = u.HasPassport
		if phone != nil || email != nil {
			if phone != nil {
				updated.Phone = *phone
			}
			if email != nil {
				updated.Email = email
				if *email == "" {
					updated.Email = nil
				}
			}
			err = tx.Model(&updated).Select("Phone", "Email").Updates(&updated).Error
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return identity.ErrConflict
			}
			if err != nil {
				return err
			}
		}
		if series == nil {
			return nil
		}
		updated.HasPassport = true
		return tx.Exec(`INSERT INTO staff_passports(user_id,passport_series,passport_number) VALUES(?,?,?)
 ON CONFLICT (user_id) DO UPDATE SET passport_series=EXCLUDED.passport_series,passport_number=EXCLUDED.passport_number`, u.ID, series, number).Error
	})
	return updated, err
}
