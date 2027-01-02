package ops

import "testing"

// TestPrivilegeOf pins the one privilege table: each operation's
// privilege, and that any other name is not found, the operations that
// left the web API among them.
func TestPrivilegeOf(t *testing.T) {
	tests := []struct {
		op     Op
		want   Privilege
		wantOK bool
	}{
		{OpListMembers, PrivilegeAdmin, true},
		{OpAddMember, PrivilegeAdmin, true},
		{OpRemoveMember, PrivilegeAdmin, true},
		{OpDemoteMember, PrivilegeAdmin, true},
		{OpListSettings, PrivilegeAdmin, true},
		{OpSetSetting, PrivilegeAdmin, true},
		{OpResetSetting, PrivilegeAdmin, true},
		{OpCreateSubmission, PrivilegeMember, true},
		{OpListSubmissions, PrivilegeMember, true},
		{OpGetSubmission, PrivilegeMember, true},
		{OpRetrySubmission, PrivilegeMember, true},
		{OpRouteUnlisted, PrivilegeMember, true},
		{OpCancelSubmission, PrivilegeMember, true},
		{OpCreateAppPassword, PrivilegeMember, true},
		{OpListMyAppPasswords, PrivilegeMember, true},
		{OpRemoveMyAppPassword, PrivilegeMember, true},
		{OpListAppPasswords, PrivilegeAdmin, true},
		{OpRemoveAppPassword, PrivilegeAdmin, true},
		{OpSetAppPasswordCap, PrivilegeAdmin, true},
		{OpServedVolume, PrivilegeAdmin, true},
		{OpListPlaylists, PrivilegeMember, true},
		{OpSetPlaylistEditors, PrivilegeMember, true},
		{OpLeavePlaylist, PrivilegeMember, true},
		{OpGetMe, PrivilegeMember, true},
		{OpListMyAlbums, PrivilegeMember, true},
		{OpSetAlbumNote, PrivilegeMember, true},
		{OpAskAdmin, PrivilegeMember, true},
		{OpNameRelease, PrivilegeMember, true},
		{OpDecideAsk, PrivilegeAdmin, true},
		{OpListWaiting, PrivilegeMember, true},
		{OpFindAlbums, PrivilegeMember, true},
		{OpReportProblem, PrivilegeMember, true},
		{OpListMyReports, PrivilegeMember, true},
		{OpAnswerReport, PrivilegeAdmin, true},
		{OpDismissReport, PrivilegeAdmin, true},
		{OpChangeRelease, PrivilegeAdmin, true},
		{OpMoveAlbum, PrivilegeAdmin, true},
		{OpRetryStopped, PrivilegeAdmin, true},
		{OpDropStopped, PrivilegeAdmin, true},
		{OpListGenres, PrivilegeAdmin, true},
		{OpAddGenre, PrivilegeAdmin, true},
		{OpSetStyleTicked, PrivilegeAdmin, true},
		{"start_backup", 0, false},
		{"job_status", 0, false},
		{"cancel_job", 0, false},
		{"catalog", 0, false},
		{"delete_everything", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		t.Run(string(tt.op), func(t *testing.T) {
			got, ok := PrivilegeOf(tt.op)
			if ok != tt.wantOK {
				t.Fatalf("PrivilegeOf(%q) ok = %v, want %v", tt.op, ok, tt.wantOK)
			}
			if ok && got != tt.want {
				t.Errorf("PrivilegeOf(%q) = %v, want %v", tt.op, got, tt.want)
			}
		})
	}
}

// TestAdminOperationNames pins the admin operations' wire names as
// literals: a client posts to each one.
func TestAdminOperationNames(t *testing.T) {
	want := map[Op]string{
		OpListMembers:  "list_members",
		OpAddMember:    "add_member",
		OpRemoveMember: "remove_member",
		OpDemoteMember: "demote_member",
		OpListSettings: "list_settings",
		OpSetSetting:   "set_setting",
		OpResetSetting: "reset_setting",
	}
	for got, literal := range want {
		if string(got) != literal {
			t.Errorf("operation constant = %q, want %q", got, literal)
		}
	}
}

// TestAppPasswordOperationNames pins the app password operations' wire
// names as literals: a client posts to each one.
func TestAppPasswordOperationNames(t *testing.T) {
	want := map[Op]string{
		OpCreateAppPassword:   "create_app_password",
		OpListMyAppPasswords:  "list_my_app_passwords",
		OpRemoveMyAppPassword: "remove_my_app_password",
		OpListAppPasswords:    "list_app_passwords",
		OpRemoveAppPassword:   "remove_app_password",
		OpSetAppPasswordCap:   "set_app_password_cap",
		OpServedVolume:        "served_volume",
	}
	for got, literal := range want {
		if string(got) != literal {
			t.Errorf("operation constant = %q, want %q", got, literal)
		}
	}
}

// TestPlaylistOperationNames pins the playlist operations' wire names as
// literals: a client posts to each one.
func TestPlaylistOperationNames(t *testing.T) {
	want := map[Op]string{
		OpListPlaylists:      "list_playlists",
		OpSetPlaylistEditors: "set_playlist_editors",
		OpLeavePlaylist:      "leave_playlist",
	}
	for got, literal := range want {
		if string(got) != literal {
			t.Errorf("operation constant = %q, want %q", got, literal)
		}
	}
}

// TestNoteOperationNames pins the wire names of get_me and the album
// note operations as literals: a client posts to each one.
func TestNoteOperationNames(t *testing.T) {
	want := map[Op]string{
		OpGetMe:        "get_me",
		OpListMyAlbums: "list_my_albums",
		OpSetAlbumNote: "set_album_note",
	}
	for got, literal := range want {
		if string(got) != literal {
			t.Errorf("operation constant = %q, want %q", got, literal)
		}
	}
}

// TestSubmissionOperationNames pins the submission operations' wire
// names as literals: a client posts to each one.
func TestSubmissionOperationNames(t *testing.T) {
	want := map[Op]string{
		OpCreateSubmission: "create_submission",
		OpListSubmissions:  "list_submissions",
		OpGetSubmission:    "get_submission",
		OpRetrySubmission:  "retry_submission",
		OpRouteUnlisted:    "route_unlisted",
		OpCancelSubmission: "cancel_submission",
		OpAskAdmin:         "ask_admin",
		OpNameRelease:      "name_release",
		OpDecideAsk:        "decide_ask",
	}
	for got, literal := range want {
		if string(got) != literal {
			t.Errorf("operation constant = %q, want %q", got, literal)
		}
	}
}

// TestQueueOperationNames pins the queue and repair operations' wire
// names as literals: a client posts to each one.
func TestQueueOperationNames(t *testing.T) {
	want := map[Op]string{
		OpListWaiting:   "list_waiting",
		OpFindAlbums:    "find_albums",
		OpReportProblem: "report_problem",
		OpListMyReports: "list_my_reports",
		OpAnswerReport:  "answer_report",
		OpDismissReport: "dismiss_report",
		OpChangeRelease: "change_release",
		OpMoveAlbum:     "move_album",
		OpRetryStopped:  "retry_stopped",
		OpDropStopped:   "drop_stopped",
	}
	for got, literal := range want {
		if string(got) != literal {
			t.Errorf("operation constant = %q, want %q", got, literal)
		}
	}
}

// TestGenreOperationNames pins the genre operations' wire names as
// literals, each an admin's: a client posts to each one.
//
// Mutation: member-allowed, a genre operation takes a member.
func TestGenreOperationNames(t *testing.T) {
	want := map[Op]string{
		OpListGenres:     "list_genres",
		OpAddGenre:       "add_genre",
		OpSetStyleTicked: "set_style_ticked",
	}
	for got, literal := range want {
		if string(got) != literal {
			t.Errorf("operation constant = %q, want %q", got, literal)
		}
		if p, ok := PrivilegeOf(Op(literal)); !ok || p != PrivilegeAdmin {
			t.Errorf("PrivilegeOf(%q) = %v, %t, want an admin's", literal, p, ok)
		}
	}
}
