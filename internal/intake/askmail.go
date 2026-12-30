package intake

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/id"
)

// askMailWait bounds the mail an ask or a hand-back sends: the reads and
// every send. The answer to the request waits on it, and the server's
// 30-second write timeout would otherwise cut the connection after a slow
// mail server and show a failure for a write that committed. The mail
// client obeys it until a connection is made, then applies its own
// 15-second limit.
const askMailWait = 10 * time.Second

// SetWaitingURL sets the address of the page that an ask's mail and a
// stopped album's link to. Call it before serving, since the mail reads it
// with no lock.
func (in *Intake) SetWaitingURL(url string) { in.cfg.WaitingURL = url }

// askedUpload is what an ask's mail says about the upload. artist and
// album are "" for an upload that has none.
type askedUpload struct {
	uploader, artist, album string
	tracks                  int
}

// mailAsk tells every live admin that the member who uploaded sub asked
// for help with it. Like [Intake.mailStalled] it runs once the ask has
// committed, outside any write, on a context a closed request does not
// cut short. A failure is logged with the link; the ask stands. The note
// goes in the body alone, and never in a header or the log.
func (in *Intake) mailAsk(ctx context.Context, sub id.ID, note string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), askMailWait)
	defer cancel()
	link := in.cfg.WaitingURL + "?open=" + sub.String()
	log := in.cfg.Log.With("link", link)

	upload, err := in.askedUpload(ctx, sub)
	if err != nil {
		log.Error("intake: ask mail not sent", "reason", err.Error())
		return
	}
	subject, body := upload.mail(note, link)
	in.mailAdmins(ctx, log, "ask", subject, body)
}

func (in *Intake) askedUpload(ctx context.Context, sub id.ID) (askedUpload, error) {
	var u askedUpload
	var route string
	err := in.cfg.Store.QueryRow(ctx, `SELECT u.display_name, `+shownColumns+`, `+trackCountColumn+`
		FROM submissions s JOIN collections c ON c.id = s.collection_id JOIN users u ON u.id = s.user_id
		WHERE s.id = ?`, roleAudio, sub).Scan(&u.uploader, &u.artist, &u.album, &route, &u.tracks)
	if err != nil {
		return askedUpload{}, fmt.Errorf("read the asked upload: %w", err)
	}
	return u, nil
}

// trackCountColumn selects, over submissions s, how many tracks the
// upload has. Its one argument is roleAudio.
const trackCountColumn = `(SELECT count(*) FROM submission_files f WHERE f.submission_id = s.id AND f.role = ? AND f.verdict IS NULL)`

// mail is the subject and body of the mail about u, with the member's
// note unless it is "".
func (u askedUpload) mail(note, link string) (subject, body string) {
	subject = u.uploader + " needs help with an upload"
	var b strings.Builder
	fmt.Fprintf(&b, "%s uploaded an album that MusicBrainz doesn’t have a match for:\n\n", u.uploader)
	if u.album != "" {
		subject = u.uploader + " needs help with " + u.album
	}
	writeUpload(&b, u.artist, u.album, u.tracks)
	if note != "" {
		writeNote(&b, u.uploader, note)
	}
	fmt.Fprintf(&b, "Decide what happens to it here:\n\n%s\n\n"+
		"Every admin gets this email. When one of you decides, it leaves the list for everyone.\n", link)
	return subject, b.String()
}

// writeUpload writes the paragraph that names an upload: its artist and
// album, unless it has no album, and how many tracks it has.
func writeUpload(b *strings.Builder, artist, album string, tracks int) {
	if album != "" {
		if artist != "" {
			b.WriteString(artist + ", ")
		}
		b.WriteString(album + "\n")
	}
	if tracks == 1 {
		b.WriteString("1 track\n\n")
	} else {
		fmt.Fprintf(b, "%d tracks\n\n", tracks)
	}
}

// noteBreaks marks each line a note starts after its first as quoted. A
// mail reader may also break a line at U+2028 or U+2029, which
// [queue.CleanNote] keeps.
var noteBreaks = strings.NewReplacer("\n", "\n> ", "\u2028", "\n> ", "\u2029", "\n> ")

// writeNote writes who's note with each of its lines quoted, as RFC 3676
// section 4.5 quotes mail, so no line of it reads as the mail's own text.
func writeNote(b *strings.Builder, who, note string) {
	fmt.Fprintf(b, "%s’s note:\n\n> %s\n\n", who, noteBreaks.Replace(note))
}
