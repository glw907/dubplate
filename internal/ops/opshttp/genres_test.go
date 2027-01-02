package opshttp

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
)

// A fakeGenres is the genre seam's counterpart to fakeAdmin.
type fakeGenres struct {
	answers map[ops.Op]fakeAnswer
	calls   []fakeCall
}

func (f *fakeGenres) ListGenres(_ context.Context, actor identity.Actor, req ops.ListGenresRequest) (ops.ListGenresResponse, error) {
	return answer[ops.ListGenresResponse](f.answers, &f.calls, ops.OpListGenres, actor, req)
}

func (f *fakeGenres) AddGenre(_ context.Context, actor identity.Actor, req ops.AddGenreRequest) (ops.AddGenreResponse, error) {
	return answer[ops.AddGenreResponse](f.answers, &f.calls, ops.OpAddGenre, actor, req)
}

func (f *fakeGenres) SetStyleTicked(_ context.Context, actor identity.Actor, req ops.SetStyleTickedRequest) (ops.SetStyleTickedResponse, error) {
	return answer[ops.SetStyleTickedResponse](f.answers, &f.calls, ops.OpSetStyleTicked, actor, req)
}

// genreSuccesses configures every genre operation to succeed, its list
// holding a genre and a style.
func genreSuccesses() map[ops.Op]fakeAnswer {
	zamrock := ops.Genre{ID: 768, Name: "Zamrock", GenreID: new(int64(14)), Ticked: true, Albums: 2}
	return map[ops.Op]fakeAnswer{
		ops.OpListGenres:     {resp: ops.ListGenresResponse{Genres: []ops.Genre{{ID: 14, Name: "Rock", Ticked: true}, zamrock}}},
		ops.OpAddGenre:       {resp: ops.AddGenreResponse{Genre: zamrock}},
		ops.OpSetStyleTicked: {resp: ops.SetStyleTickedResponse{}},
	}
}

// TestGenreOperations: each genre operation refuses a member before its
// seam is reached, and gives an admin's request to one method of it.
func TestGenreOperations(t *testing.T) {
	for _, tt := range []struct {
		op     ops.Op
		body   string
		want   any
		answer string
	}{
		{ops.OpListGenres, `{}`, ops.ListGenresRequest{},
			`{"genres":[{"id":14,"name":"Rock","ticked":true,"albums":0},{"id":768,"name":"Zamrock","genre_id":14,"ticked":true,"albums":2}]}`},
		{ops.OpAddGenre, `{"name":"Zamrock","genre_id":14}`, ops.AddGenreRequest{Name: "Zamrock", GenreID: new(int64(14))},
			`{"genre":{"id":768,"name":"Zamrock","genre_id":14,"ticked":true,"albums":2}}`},
		{ops.OpAddGenre, `{"name":"Sea Shanty"}`, ops.AddGenreRequest{Name: "Sea Shanty"},
			`{"genre":{"id":768,"name":"Zamrock","genre_id":14,"ticked":true,"albums":2}}`},
		{ops.OpSetStyleTicked, `{"style_id":256,"ticked":true}`, ops.SetStyleTickedRequest{StyleID: 256, Ticked: true}, `{}`},
	} {
		t.Run(string(tt.op), func(t *testing.T) {
			f := newFixture(t, grant(ann, ops.PrivilegeMember))
			rec := f.post(tt.op, tt.body)
			if code, _, _ := errorAnswer(t, rec); rec.Code != http.StatusForbidden || code != ops.CodeForbidden || operationCalls(f) != 0 {
				t.Errorf("a member's call = %d %s with %d seam calls, want 403 forbidden and none", rec.Code, rec.Body, operationCalls(f))
			}

			f = newFixture(t, grant(ann, ops.PrivilegeAdmin))
			rec = f.post(tt.op, tt.body)
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != tt.answer {
				t.Errorf("an admin's call = %d %s, want 200 %s", rec.Code, got, tt.answer)
			}
			if len(f.genres.calls) != 1 || operationCalls(f) != 1 {
				t.Fatalf("an admin's call reached %d seam methods, want 1", operationCalls(f))
			}
			if got := f.genres.calls[0]; got.op != tt.op || got.actor.String() != annWire || !reflect.DeepEqual(got.req, tt.want) {
				t.Errorf("the seam received %+v, want %s as ann with %+v", got, tt.op, tt.want)
			}
		})
	}
}
