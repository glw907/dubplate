package pictures

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/doctor"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
)

// plantToken writes a Discogs token file holding value at mode under
// state, as the tokens package would, without asking a service.
func plantToken(t *testing.T, state, value string, mode os.FileMode) {
	t.Helper()
	dir := filepath.Join(state, "tokens")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "discogs")
	if err := os.WriteFile(path, []byte(`{"token":"`+value+`"}`+"\n"), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

// pictureRegistry declares the picture settings alone.
func pictureRegistry() *config.Registry {
	reg := config.NewRegistry()
	Register(reg)
	return reg
}

// discogsOn is an admin's cover switch list with Discogs on.
var discogsOn = settings.Facts{Rows: []settings.Row{
	{Key: "DUBPLATE_PICTURES_COVER_SOURCES", Value: "cover_art_archive,files,discogs", Source: settings.SourceAdmin},
}}

// currentStore is a store doctor vouches for.
var currentStore = store.Report{State: store.StateCurrent, Facts: &store.Facts{}}

// The switch list rows as settings.DoctorRows prints them, before a
// refinement.
var (
	coverSwitchRow = doctor.Row{Name: "DUBPLATE_PICTURES_COVER_SOURCES", Status: "cover row"}
	photoSwitchRow = doctor.Row{Name: "DUBPLATE_PICTURES_PHOTO_SOURCES", Status: "photo row"}
	orderSwitchRow = doctor.Row{Name: "DUBPLATE_PICTURES_COVER_ORDER", Status: "order row"}
)

func TestDoctorTokenRow(t *testing.T) {
	const token = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd"
	missing := "; discogs is on but has no token: set it up on Covers and photos"
	tests := []struct {
		name   string
		facts  settings.Facts
		report store.Report
		mode   os.FileMode // zero plants no token
		want   []doctor.Row
	}{
		{
			name: "Discogs on with no token", facts: discogsOn, report: currentStore,
			want: []doctor.Row{{Name: coverSwitchRow.Name, Status: "cover row" + missing, Failed: true}, photoSwitchRow, orderSwitchRow},
		},
		{
			name: "Discogs on as a photo source with no token", report: currentStore,
			facts: settings.Facts{Rows: []settings.Row{{Key: "DUBPLATE_PICTURES_PHOTO_SOURCES", Value: "discogs", Source: settings.SourceAdmin}}},
			want:  []doctor.Row{coverSwitchRow, {Name: photoSwitchRow.Name, Status: "photo row" + missing, Failed: true}, orderSwitchRow},
		},
		{
			name: "Discogs on with a token", facts: discogsOn, report: currentStore, mode: 0o600,
			want: []doctor.Row{{Name: coverSwitchRow.Name, Status: "cover row; discogs token set"}, photoSwitchRow, orderSwitchRow},
		},
		{
			name: "Discogs off with none", report: currentStore,
			want: []doctor.Row{coverSwitchRow, photoSwitchRow, orderSwitchRow},
		},
		{
			name: "Discogs off with a token", report: currentStore, mode: 0o600,
			want: []doctor.Row{coverSwitchRow, photoSwitchRow, orderSwitchRow},
		},
		{
			name: "a token file at 0644", facts: discogsOn, report: currentStore, mode: 0o644,
			want: []doctor.Row{
				{Name: coverSwitchRow.Name, Status: "cover row; discogs token file mode 0644, want 0600", Failed: true},
				{Name: photoSwitchRow.Name, Status: "photo row; discogs token file mode 0644, want 0600", Failed: true},
				orderSwitchRow,
			},
		},
		{
			name: "a token file at 0640 in a store doctor does not vouch for", facts: discogsOn, report: store.Report{State: store.StateNewer}, mode: 0o640,
			want: []doctor.Row{
				{Name: coverSwitchRow.Name, Status: "cover row; discogs token file mode 0640, want 0600", Failed: true},
				{Name: photoSwitchRow.Name, Status: "photo row; discogs token file mode 0640, want 0600", Failed: true},
				orderSwitchRow,
			},
		},
		{
			name: "Discogs on with no token in a store doctor does not vouch for", facts: discogsOn, report: store.Report{State: store.StateNewer},
			want: []doctor.Row{coverSwitchRow, photoSwitchRow, orderSwitchRow},
		},
		{
			name: "a refused switch list", report: currentStore,
			facts: settings.Facts{Rows: []settings.Row{
				{Key: "DUBPLATE_PICTURES_COVER_SOURCES", Value: "nowhere", Source: settings.SourceAdmin},
				{Key: "DUBPLATE_PICTURES_PHOTO_SOURCES", Value: "discogs", Source: settings.SourceAdmin},
			}},
			want: []doctor.Row{coverSwitchRow, photoSwitchRow, orderSwitchRow},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := t.TempDir()
			if tt.mode != 0 {
				plantToken(t, state, token, tt.mode)
			}
			check := CheckTokens([]string{config.StateDirKey + "=" + state}, pictureRegistry(), tt.report, tt.facts)
			for i, row := range []doctor.Row{coverSwitchRow, photoSwitchRow, orderSwitchRow} {
				if got := check.Refine(row); got != tt.want[i] {
					t.Errorf("Refine(%s) = %+v, want %+v", row.Name, got, tt.want[i])
				}
			}
		})
	}
}

// TestTokenIsNeverShown proves no refined doctor row carries a saved
// token, in any state the refinement reports.
func TestTokenIsNeverShown(t *testing.T) {
	const marker = "MarkerToken0123456789MarkerToken01234567"
	for _, mode := range []os.FileMode{0o600, 0o644} {
		for _, facts := range []settings.Facts{discogsOn, {}} {
			state := t.TempDir()
			plantToken(t, state, marker, mode)
			check := CheckTokens([]string{config.StateDirKey + "=" + state}, pictureRegistry(), currentStore, facts)
			for _, row := range []doctor.Row{coverSwitchRow, photoSwitchRow} {
				if got := check.Refine(row); strings.Contains(got.Name+got.Status, marker) {
					t.Errorf("the row %+v carries the token", got)
				}
			}
		}
	}
}
