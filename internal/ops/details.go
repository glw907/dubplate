package ops

// A Detail is an enumerated name finer than an [Error]'s Code, which a
// client may branch on where Reason is free text. A client treats a
// value it does not know as opaque, since the set grows additively
// within a version.
type Detail string

// The values an [Error]'s Detail takes.
const (
	DetailDuplicateAddress     Detail = "duplicate_address"
	DetailDuplicateUsername    Detail = "duplicate_username"
	DetailDuplicatePrincipal   Detail = "duplicate_principal"
	DetailInvalidAddress       Detail = "invalid_address"
	DetailInvalidDisplayName   Detail = "invalid_display_name"
	DetailBlankDisplayName     Detail = "blank_display_name"
	DetailInvalidUsername      Detail = "invalid_username"
	DetailMissingUsername      Detail = "missing_username"
	DetailLastAdmin            Detail = "last_admin"
	DetailEnvironmentSets      Detail = "environment_sets"
	DetailBusy                 Detail = "busy"
	DetailStoreURL             Detail = "store_url"
	DetailExtra                Detail = "extra"
	DetailManifest             Detail = "manifest"
	DetailBlankEnteredArtist   Detail = "blank_entered_artist"
	DetailLongEnteredArtist    Detail = "long_entered_artist"
	DetailInvalidEnteredArtist Detail = "invalid_entered_artist"
	DetailBlankEnteredAlbum    Detail = "blank_entered_album"
	DetailLongEnteredAlbum     Detail = "long_entered_album"
	DetailInvalidEnteredAlbum  Detail = "invalid_entered_album"
	DetailBlankEnteredTitle    Detail = "blank_entered_title"
	DetailLongEnteredTitle     Detail = "long_entered_title"
	DetailInvalidEnteredTitle  Detail = "invalid_entered_title"
	DetailEnteredYear          Detail = "entered_year"
	DetailPictureFormat        Detail = "picture_format"
	DetailPictureTooLarge      Detail = "picture_too_large"
	DetailPictureTooComplex    Detail = "picture_too_complex"
	DetailPictureTooSmall      Detail = "picture_too_small"
	DetailAppPasswordCap       Detail = "app_password_cap"
	DetailUnknownMember        Detail = "unknown_member"
	DetailNoteTooLong          Detail = "note_too_long"

	// The decision queue's.
	DetailNotAReleaseLink        Detail = "not_a_release_link"
	DetailNoSuchRelease          Detail = "no_such_release"
	DetailReleaseWeak            Detail = "release_weak"
	DetailReleaseHeld            Detail = "release_held"
	DetailMusicBrainzUnreachable Detail = "musicbrainz_unreachable"
	DetailNotWaiting             Detail = "not_waiting"
	DetailAlbumBusy              Detail = "album_busy"
	DetailNeedsRelease           Detail = "needs_release"
	DetailAlbumGone              Detail = "album_gone"
	DetailAlreadyReported        Detail = "already_reported"

	// The genre list's.
	DetailInvalidGenreName Detail = "invalid_genre_name"
	DetailGenreListFull    Detail = "genre_list_full"
)
