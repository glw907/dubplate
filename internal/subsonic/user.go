package subsonic

import (
	"strings"

	"github.com/glw907/dubplate/internal/opensubsonic"
)

// userEndpoints reads the signed-in member's own account.
var userEndpoints = map[string]handler{
	"getUser":   getUser,
	"tokenInfo": tokenInfo,
}

// codeNotAuthorized is error 50: the user may not do what was asked.
const codeNotAuthorized opensubsonic.Code = 50

// user is getUser's payload. The roles say what a music app may do
// here: stream, download, read covers, and share. dubplate's music API
// serves no administration, settings, upload, playlist, comment,
// podcast, jukebox, or video method, so those roles are false for every
// member, an admin included, and no member scrobbles yet.
type user struct {
	Username            string `json:"username" xml:"username,attr"`
	ScrobblingEnabled   bool   `json:"scrobblingEnabled" xml:"scrobblingEnabled,attr"`
	AdminRole           bool   `json:"adminRole" xml:"adminRole,attr"`
	SettingsRole        bool   `json:"settingsRole" xml:"settingsRole,attr"`
	DownloadRole        bool   `json:"downloadRole" xml:"downloadRole,attr"`
	UploadRole          bool   `json:"uploadRole" xml:"uploadRole,attr"`
	PlaylistRole        bool   `json:"playlistRole" xml:"playlistRole,attr"`
	CoverArtRole        bool   `json:"coverArtRole" xml:"coverArtRole,attr"`
	CommentRole         bool   `json:"commentRole" xml:"commentRole,attr"`
	PodcastRole         bool   `json:"podcastRole" xml:"podcastRole,attr"`
	StreamRole          bool   `json:"streamRole" xml:"streamRole,attr"`
	JukeboxRole         bool   `json:"jukeboxRole" xml:"jukeboxRole,attr"`
	ShareRole           bool   `json:"shareRole" xml:"shareRole,attr"`
	VideoConversionRole bool   `json:"videoConversionRole" xml:"videoConversionRole,attr"`
}

// getUser answers the signed-in member's own account. Any other name
// answers error 50, whether or not a member holds it, so the method
// tells a caller nothing about another member.
func getUser(c *call) {
	name := c.query.Get("username")
	if name == "" {
		c.fail(opensubsonic.CodeMissingParameter, "Required parameter is missing: username.")
		return
	}
	// Usernames match without regard to ASCII case, as the users
	// table's NOCASE collation compares them.
	if asciiLower(name) != asciiLower(c.member.Username) {
		c.fail(codeNotAuthorized, "You can read only your own account.")
		return
	}
	c.reply(opensubsonic.Payload{Name: "user", Value: user{
		Username:     c.member.Username,
		DownloadRole: true,
		CoverArtRole: true,
		StreamRole:   true,
		ShareRole:    true,
	}})
}

// tokenInfoPayload is tokenInfo's payload.
type tokenInfoPayload struct {
	Username string `json:"username" xml:"username,attr"`
}

// tokenInfo answers the username the credential signed in as.
func tokenInfo(c *call) {
	c.reply(opensubsonic.Payload{Name: "tokenInfo", Value: tokenInfoPayload{Username: c.member.Username}})
}

// asciiLower folds only ASCII letters, as SQLite's NOCASE does, so two
// names that differ in a non-ASCII letter's case stay distinct.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}
