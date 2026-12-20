package service

import (
	"context"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/report"
)

// ------------------------------------------------------------------------------
// ReportRepository гарантирует единый момент чтения разделов отчёта.
type ReportRepository interface {
	Snapshot(context.Context, report.Query) (report.Snapshot, error)
}

// ------------------------------------------------------------------------------
// ReportService ограничивает финансовую и сводную отчётность администратором.
type ReportService struct{ repo ReportRepository }

// ------------------------------------------------------------------------------
// NewReportService связывает расчёты с хранилищем.
func NewReportService(repo ReportRepository) *ReportService { return &ReportService{repo} }

// ------------------------------------------------------------------------------
// Generate повторяет сверку на каждом запросе.
func (s *ReportService) Generate(ctx context.Context, u identity.User, q report.Query) (report.Document, error) {
	if u.Role != identity.RoleAdmin {
		return report.Document{}, ErrForbidden
	}
	snapshot, err := s.repo.Snapshot(ctx, q)
	if err != nil {
		return report.Document{}, err
	}
	return report.Build(q, snapshot), nil
}
