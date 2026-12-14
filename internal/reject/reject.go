// Package reject holds the reasons intake refuses or flags a submission, one
// enumerable set. It is the authority for their wording, which the uploader
// page, the API, and the mail share verbatim.
package reject

import (
	"fmt"
	"slices"
	"strings"
)

// Code is a reason's stable wire identifier: lowercase snake_case.
type Code string

// The codes callers name. A blocking reason refuses a submission or a file;
// a non-blocking one is a warning shown beside a verdict.
const (
	BadExtension           Code = "bad_extension"
	Corrupt                Code = "corrupt"
	BelowCDQuality         Code = "below_cd_quality"
	TooLarge               Code = "too_large"
	UnpackFailed           Code = "unpack_failed"
	UnsafePath             Code = "unsafe_path"
	NoSpace                Code = "no_space"
	TooManySessions        Code = "too_many_sessions"
	MissingSource          Code = "missing_source"
	UploadsOff             Code = "uploads_off"
	OverQuota              Code = "over_quota"
	TooManyFiles           Code = "too_many_files"
	PathTooDeep            Code = "path_too_deep"
	NoAudio                Code = "no_audio"
	TagsTooLarge           Code = "tags_too_large"
	PictureTooLarge        Code = "picture_too_large"
	UnsupportedFLAC        Code = "unsupported_flac"
	SourceDamaged          Code = "source_damaged"
	EmptyTrack             Code = "empty_track"
	MissingTrackNumber     Code = "missing_track_number"
	DuplicateTrackPosition Code = "duplicate_track_position"
	IncompleteAlbum        Code = "incomplete_album"
	AlreadyInLibrary       Code = "already_in_library"
	CouldNotCheck          Code = "could_not_check"
	ID3Tags                Code = "id3_tags"
	NoCoverArt             Code = "no_cover_art"
	TrackTotalDiffers      Code = "track_total_differs"
	ExtrasDropped          Code = "extras_dropped"
)

// Reason is one entry of the set. Its JSON form is the wire's reason object:
// the code and the three strings a page shows.
type Reason struct {
	Code     Code   `json:"code"`
	Label    string `json:"label"`
	Friendly string `json:"friendly"`
	NextStep string `json:"next_step"`
	Blocking bool   `json:"-"`
}

// otherFormats is bad_extension once the configured formats are not FLAC
// alone. [BadExtensionFor] fills its Friendly's verb with their names.
var otherFormats = Reason{Code: BadExtension, Label: "wrong format", Blocking: true,
	Friendly: "This isn't one of the formats this library accepts (%s).",
	NextStep: "Get a copy in one of these formats and upload that instead."}

var reasons = []Reason{
	{Code: BadExtension, Label: "not FLAC", Blocking: true,
		Friendly: "This isn't a FLAC file, and this library accepts only lossless FLAC.",
		NextStep: "Download this album as FLAC and upload that instead."},
	{Code: "symlink", Label: "shortcut file", Blocking: true,
		Friendly: "This is a shortcut, not the music file itself.",
		NextStep: "Replace it with the real file and upload it again."},
	{Code: Corrupt, Label: "damaged during upload", Blocking: true,
		Friendly: "This file was damaged during the upload. Uploading it again usually fixes this.",
		NextStep: "Upload it again from the original file."},
	{Code: BelowCDQuality, Label: "below CD quality", Blocking: true,
		Friendly: "This FLAC is below CD quality.",
		NextStep: "Get a CD-quality or better FLAC and upload that instead."},
	{Code: TooLarge, Label: "too big", Blocking: true,
		Friendly: "This upload is larger than this library allows.",
		NextStep: "Ask the admin to add it for you."},
	{Code: UnpackFailed, Label: "couldn't open", Blocking: true,
		Friendly: "dubplate couldn't open this .zip file.",
		NextStep: "Make the .zip file again, and then upload it."},
	{Code: UnsafePath, Label: "unsafe file path", Blocking: true,
		Friendly: "This .zip file contains a file path dubplate can't safely use.",
		NextStep: "Make a new .zip file from the album folder, and then upload it."},
	{Code: NoSpace, Label: "library is full", Blocking: true,
		Friendly: "This library doesn't have enough free space to accept this upload right now.",
		NextStep: "Try again in a little while, or let the admin know if this keeps happening."},
	{Code: TooManySessions, Label: "too many uploads", Blocking: true,
		Friendly: "You already have the maximum number of uploads in progress.",
		NextStep: "Wait for one of your other uploads to finish, then try again."},

	{Code: MissingSource, Label: "source missing", Blocking: true,
		Friendly: "This upload doesn't say where the music came from.",
		NextStep: "Choose where it came from, then upload it again."},
	{Code: UploadsOff, Label: "uploads paused", Blocking: true,
		Friendly: "Uploads are turned off right now.",
		NextStep: "Check back later, or ask the admin when uploads will open again."},
	{Code: OverQuota, Label: "over your limit", Blocking: true,
		Friendly: "This upload would put you over your storage limit in this library.",
		NextStep: "Ask the admin for more space, or upload less at a time."},
	{Code: TooManyFiles, Label: "too many files", Blocking: true,
		Friendly: "This upload has more files than this library takes at once.",
		NextStep: "Remove files you don't need, such as extra scans, or ask the admin to add it for you."},
	{Code: PathTooDeep, Label: "folders too deep", Blocking: true,
		Friendly: "Some files are in folders nested more deeply than this library allows.",
		NextStep: "Move them closer to the top folder, and then upload again."},
	{Code: NoAudio, Label: "no music found", Blocking: true,
		Friendly: "This upload has no music files in it.",
		NextStep: "Check that you picked the right folder or .zip file, and then upload again."},
	{Code: TagsTooLarge, Label: "details too big", Blocking: true,
		Friendly: "The song details in this file are larger than this library allows.",
		NextStep: "Remove some details in your music app and upload the file again, or ask the admin to add it for you."},
	{Code: PictureTooLarge, Label: "picture too big", Blocking: true,
		Friendly: "The pictures stored inside this file are larger than this library allows.",
		NextStep: "Shrink or remove them and upload the file again."},
	{Code: UnsupportedFLAC, Label: "unsupported bit depth", Blocking: true,
		Friendly: "This FLAC uses a bit depth this library doesn't take.",
		NextStep: "Export it again as 16-bit, 20-bit, or 24-bit FLAC."},
	{Code: SourceDamaged, Label: "damaged at source", Blocking: true,
		Friendly: "This file uploaded correctly, but it was already damaged before you uploaded it.",
		NextStep: "Get an undamaged copy from where you got it. Uploading this copy again won't help."},
	{Code: EmptyTrack, Label: "empty track", Blocking: true,
		Friendly: "This track is zero seconds long.",
		NextStep: "Check the original, then upload a complete copy."},
	{Code: MissingTrackNumber, Label: "no track number", Blocking: true,
		Friendly: "dubplate can't find a track number in this file, and it needs one to put the album in order.",
		NextStep: "Add the track numbers in your music app, then upload the album again."},
	{Code: DuplicateTrackPosition, Label: "same track number", Blocking: true,
		Friendly: "Two tracks in this album share one track number.",
		NextStep: "Fix the numbering in your music app, then upload the album again."},
	{Code: IncompleteAlbum, Label: "album incomplete", Blocking: true,
		Friendly: "This album's track numbers skip or don't match its track count, so it looks incomplete.",
		NextStep: "Find the missing tracks and upload the whole album together."},
	{Code: AlreadyInLibrary, Label: "already in library", Blocking: true,
		Friendly: "This music is already in this library.",
		NextStep: "You don't need to upload it again. Search this library to find it."},
	{Code: CouldNotCheck, Label: "check didn't finish", Blocking: true,
		Friendly: "dubplate couldn't finish checking this. The problem is on dubplate's side, not something you did.",
		NextStep: "Try again in a little while, or let the admin know if this keeps happening."},
	{Code: ID3Tags, Label: "ID3 tags", Blocking: true,
		Friendly: "This FLAC file carries ID3 tags, which belong on MP3s, and this library doesn't accept them.",
		NextStep: "Run mid3v2 --delete-all on the file to remove them, then upload it again."},

	{Code: NoCoverArt, Label: "no cover",
		Friendly: "This album has no cover picture.",
		NextStep: "You can add it without a cover, or cancel, add a cover picture to the files, and upload it again."},
	{Code: TrackTotalDiffers, Label: "track count differs",
		Friendly: "The files say this album has a different number of tracks than you uploaded.",
		NextStep: "Check that every track is here. If the album is complete, you can leave it as it is."},
	{Code: ExtrasDropped, Label: "extras left out",
		Friendly: "When you upload separate tracks, only the music files are added, so the other files in the .zip file were left out.",
		NextStep: "If you wanted them kept, upload the whole album instead."},
}

// All returns every reason in the set, adopted reasons first.
func All() []Reason { return slices.Clone(reasons) }

// Lookup returns the reason for code, and false when the set holds none.
func Lookup(code Code) (Reason, bool) {
	i := slices.IndexFunc(reasons, func(r Reason) bool { return r.Code == code })
	if i < 0 {
		return Reason{}, false
	}
	return reasons[i], true
}

// Of returns the reason for a code the caller names as a constant. It panics on
// a code the set lacks, which is a programming error; use [Lookup] for text read
// from storage.
func Of(code Code) Reason {
	r, ok := Lookup(code)
	if !ok {
		panic("reject: unknown code " + string(code))
	}
	return r
}

// BadExtensionFor returns bad_extension rendered for the configured format
// names. FLAC alone renders the adopted strings; any other set names its
// formats and asks for a copy in one of them.
func BadExtensionFor(formats []string) Reason {
	if len(formats) == 1 && formats[0] == "flac" {
		return Of(BadExtension)
	}
	r := otherFormats
	r.Friendly = fmt.Sprintf(r.Friendly, joinFormats(formats))
	return r
}

// joinFormats upper-cases each name and joins them as English: "A", "A or B",
// "A, B, or C". It returns "" for no names.
func joinFormats(formats []string) string {
	names := make([]string, len(formats))
	for i, f := range formats {
		names[i] = strings.ToUpper(f)
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " or " + names[1]
	}
	return strings.Join(names[:len(names)-1], ", ") + ", or " + names[len(names)-1]
}
