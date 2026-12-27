package queueops

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// FindAlbums implements [ops.Queue].
func (s *Service) FindAlbums(context.Context, identity.Actor, ops.Privilege, ops.FindAlbumsRequest) (ops.FindAlbumsResponse, error) {
	return ops.FindAlbumsResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}

// ReportProblem implements [ops.Queue].
func (s *Service) ReportProblem(context.Context, identity.Actor, ops.ReportProblemRequest) (ops.ReportProblemResponse, error) {
	return ops.ReportProblemResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}

// ListMyReports implements [ops.Queue].
func (s *Service) ListMyReports(context.Context, identity.Actor, ops.ListMyReportsRequest) (ops.ListMyReportsResponse, error) {
	return ops.ListMyReportsResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}

// AnswerReport implements [ops.Queue].
func (s *Service) AnswerReport(context.Context, identity.Actor, ops.AnswerReportRequest) (ops.AnswerReportResponse, error) {
	return ops.AnswerReportResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}

// DismissReport implements [ops.Queue].
func (s *Service) DismissReport(context.Context, identity.Actor, ops.DismissReportRequest) (ops.DismissReportResponse, error) {
	return ops.DismissReportResponse{}, ops.NewError(ops.CodeUnavailable, "not built yet")
}
