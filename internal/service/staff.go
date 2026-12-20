package service

import (
	"context"
	"time"

	"bambam/internal/domain/identity"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// StaffEdit ограничивает редактирование личными данными и условиями работы.
type StaffEdit struct {
	identity.PersonalEdit
	Available  *bool            `json:"available"`
	HourlyRate *decimal.Decimal `json:"hourlyRate"`
}

// ------------------------------------------------------------------------------
// Staff открывает справочник сотрудников только администратору.
func (s *AuthService) Staff(ctx context.Context, u identity.User, id *uuid.UUID, page, limit int) ([]identity.Staff, error) {
	if u.Role != identity.RoleAdmin {
		return nil, ErrForbidden
	}
	return s.repo.Staff(ctx, id, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// EditStaff проверяет обе формы изменения и запрещает подмену роли.
func (s *AuthService) EditStaff(ctx context.Context, u identity.User, id uuid.UUID, in StaffEdit, method string) (identity.Staff, error) {
	if u.Role != identity.RoleAdmin {
		return identity.Staff{}, ErrForbidden
	}
	return s.repo.EditStaff(ctx, id, method == "DELETE", func(staff *identity.Staff) error {
		if method == "DELETE" {
			return nil
		}
		if in == (StaffEdit{}) {
			return ErrInvalid
		}
		if method == "PUT" {
			if in.FirstName == nil || in.LastName == nil || in.Phone == nil || in.BirthDate == nil || in.Available == nil || in.HourlyRate == nil {
				return ErrInvalid
			}
			staff.MiddleName = nil
			staff.Email = nil
		}
		if !in.Apply(&staff.User, time.Now()) {
			return ErrInvalid
		}
		if in.Available != nil {
			staff.Available = *in.Available
		}
		if v := in.HourlyRate; v != nil {
			if v.IsNegative() || v.Exponent() < -2 || v.Exponent() > 10 || v.GreaterThanOrEqual(decimal.New(1, 10)) {
				return ErrInvalid
			}
			staff.HourlyRate = *v
		}
		return nil
	})
}

// ------------------------------------------------------------------------------
// History ограничивает доступ к истории и персональным данным администратором.
func (s *AuthService) History(ctx context.Context, u identity.User, f identity.HistoryFilter, page, limit int) ([]identity.Change, error) {
	if u.Role != identity.RoleAdmin {
		return nil, ErrForbidden
	}
	return s.repo.History(ctx, f, (page-1)*limit, limit)
}
