//go:build rendered

package main

import (
	"testing"

	"github.com/glw907/dubplate/internal/ops"
)

// renderedReportRows are the rows of "Report a problem"
// (web/scripts/rendered/report.ts).
var renderedReportRows = []renderedRow{
	{id: "report/find-390", consumptions: 1},
	{id: "report/find-1280", consumptions: 1},
	{id: "report/form-390", consumptions: 1},
	{id: "report/form-1280", consumptions: 1},
	{id: "report/mine-390", consumptions: 1},
	{id: "report/mine-1280", consumptions: 1},
	{id: "report/none-390", consumptions: 1},
	{id: "report/none-1280", consumptions: 1},
	{id: "report/find", consumptions: 1},
	{id: "report/send", consumptions: 1},
	{id: "report/refusals", consumptions: 1},
	{id: "report/mine", consumptions: 1},
	{id: "report/real-server", consumptions: 2},
}

// TestRenderedReport runs the rows of "Report a problem" alone, on the
// same fixture server TestRendered builds, with
// DUBPLATE_RENDERED_ONLY=report. Fixture state: every row but the last
// signs in as the member and answers get_me, find_albums, report_problem,
// and list_my_reports itself from web/scripts/rendered/fixtures. The
// real-server row intercepts nothing: the server holds the
// seeded "Album 05", and in TestRendered an earlier row has left the
// member a closed report on it.
func TestRenderedReport(t *testing.T) {
	runRenderedAlone(t, "report", renderedReportRows)
}

// TestReportFixturesMatchTheServer holds each answer the rows of "Report
// a problem" draw to the server's own type, so that a field the server
// renames or drops cannot live on in a fixture.
func TestReportFixturesMatchTheServer(t *testing.T) {
	checkRenderedFixtures(t, "find_albums", func() any { return new(ops.FindAlbumsResponse) })
	checkRenderedFixtures(t, "report_problem", func() any { return new(ops.ReportProblemResponse) })
	checkRenderedFixtures(t, "list_my_reports", func() any { return new(ops.ListMyReportsResponse) })
}
