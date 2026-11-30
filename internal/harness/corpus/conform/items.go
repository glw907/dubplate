package conform

import "github.com/glw907/dubplate/internal/engine/matcher"

// The beets item field names [projectItemFields] reads each
// [matcher.ItemFields] member from.
const (
	fieldArtist        = "artist"
	fieldAlbum         = "album"
	fieldAlbumArtist   = "albumartist"
	fieldYear          = "year"
	fieldDiscTotal     = "disctotal"
	fieldMBAlbumID     = "mb_albumid"
	fieldLabel         = "label"
	fieldBarcode       = "barcode"
	fieldCatalogNum    = "catalognum"
	fieldCountry       = "country"
	fieldMedia         = "media"
	fieldAlbumDisambig = "albumdisambig"
	fieldDataSource    = "data_source"
	fieldLength        = "length"
	fieldTitle         = "title"
	fieldTrack         = "track"
	fieldMBTrackID     = "mb_trackid"
	fieldDisc          = "disc"
	fieldComp          = "comp"
)

// projectItemFields builds a [matcher.ItemFields] from raw, an untyped
// field bag shaped exactly like a corpus case's decoded Input.Items
// entry (json.Unmarshal into map[string]any, so an integer value may
// arrive as float64). It reproduces beets' typed-default projection: a
// beets Item.get returns the field's own type's zero value for a field
// the underlying record never set, not an absent marker, and a field
// this function cannot read as its declared type is treated the same as
// an absent one.
func projectItemFields(raw map[string]any) matcher.ItemFields {
	return matcher.ItemFields{
		Artist:        stringField(raw, fieldArtist),
		Album:         stringField(raw, fieldAlbum),
		AlbumArtist:   stringField(raw, fieldAlbumArtist),
		Year:          intField(raw, fieldYear),
		DiscTotal:     intField(raw, fieldDiscTotal),
		MBAlbumID:     stringField(raw, fieldMBAlbumID),
		Label:         stringField(raw, fieldLabel),
		Barcode:       stringField(raw, fieldBarcode),
		CatalogNum:    stringField(raw, fieldCatalogNum),
		Country:       stringField(raw, fieldCountry),
		Media:         stringField(raw, fieldMedia),
		AlbumDisambig: stringField(raw, fieldAlbumDisambig),
		DataSource:    stringField(raw, fieldDataSource),
		Length:        floatField(raw, fieldLength),
		Title:         stringField(raw, fieldTitle),
		Track:         intField(raw, fieldTrack),
		MBTrackID:     stringField(raw, fieldMBTrackID),
		Disc:          intField(raw, fieldDisc),
		Comp:          boolField(raw, fieldComp),
	}
}

// stringField, intField and floatField read raw[key] through the
// component replay's readers, discarding the wrong-type error those
// return, so a field this projection cannot read as its declared type
// yields the type's zero value.
func stringField(raw map[string]any, key string) string {
	s, _ := stringAny(raw, key)
	return s
}

func intField(raw map[string]any, key string) int {
	n, _ := intAny(raw, key)
	return n
}

func floatField(raw map[string]any, key string) float64 {
	f, _ := floatAny(raw, key)
	return f
}

// boolField returns raw[key] as a bool, or false when key is absent or
// holds a non-bool value, reproducing beets' typed-default projection
// for a field whose declared type is bool.
//
// It accepts a JSON bool only. beets stores comp as a types.Boolean
// integer flag, so a case carrying "comp": 1 would project false here
// and True in the shim; every committed case that carries comp carries
// it as JSON true, so nothing moves today. intField has the matching
// shape for a number: encoding/json decodes one into map[string]any as
// float64, and intAny accepts that arrival.
func boolField(raw map[string]any, key string) bool {
	b, _ := raw[key].(bool)
	return b
}
