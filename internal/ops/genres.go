package ops

import (
	"context"

	"github.com/glw907/dubplate/internal/identity"
)

// The genre operations: an admin's reads and changes of the genre list.
const (
	OpListGenres     Op = "list_genres"
	OpAddGenre       Op = "add_genre"
	OpSetStyleTicked Op = "set_style_ticked"
)

// A Genre is one row of the genre list, a genre or a style.
type Genre struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// GenreID is the genre a style is under, and nil for a genre.
	GenreID *int64 `json:"genre_id,omitempty"`
	// Ticked is always true of a genre.
	Ticked bool `json:"ticked"`
	// Albums is how many albums the caller can see that have it.
	Albums int `json:"albums"`
}

// A ListGenresRequest asks for the genre list. It carries no fields.
type ListGenresRequest struct{}

// A ListGenresResponse is every row of the genre list, by id.
type ListGenresResponse struct {
	Genres []Genre `json:"genres"`
}

// An AddGenreRequest adds Name to the list, as a style of GenreID or,
// when GenreID is nil, as a genre.
type AddGenreRequest struct {
	Name    string `json:"name"`
	GenreID *int64 `json:"genre_id,omitempty"`
}

// An AddGenreResponse is the row added.
type AddGenreResponse struct {
	Genre Genre `json:"genre"`
}

// A SetStyleTickedRequest ticks or unticks a style.
type SetStyleTickedRequest struct {
	StyleID int64 `json:"style_id"`
	Ticked  bool  `json:"ticked"`
}

// A SetStyleTickedResponse acknowledges a tick. It carries no fields.
type SetStyleTickedResponse struct{}

// A Genres is what an admin reaches the genre operations through.
type Genres interface {
	// ListGenres returns the genre list.
	ListGenres(ctx context.Context, actor identity.Actor, req ListGenresRequest) (ListGenresResponse, error)
	// AddGenre adds a genre or a ticked style, then picks every album's
	// genres again. It answers [CodeInvalidRequest], with
	// [DetailInvalidGenreName] for a name that can't be used and
	// [DetailGenreListFull] for a full list, and with no detail for a
	// GenreID that is not a genre's.
	AddGenre(ctx context.Context, actor identity.Actor, req AddGenreRequest) (AddGenreResponse, error)
	// SetStyleTicked ticks or unticks a style and changes no album. It
	// answers [CodeInvalidRequest] for an id that is not a style's.
	SetStyleTicked(ctx context.Context, actor identity.Actor, req SetStyleTickedRequest) (SetStyleTickedResponse, error)
}
