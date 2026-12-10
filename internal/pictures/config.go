package pictures

import (
	"strings"

	"github.com/glw907/dubplate/internal/config"
)

// The sources a cover or a photo may come from, in the order a walk
// asks them by default. A name an order omits ranks after the names it
// gives, in this order.
var (
	coverSources = []string{"cover_art_archive", "files", "discogs", "deezer"}
	photoSources = []string{"wikimedia_commons", "discogs", "deezer"}
)

// The picture-source settings. Each is a list read at the next
// operation and none is sensitive, so an admin turns a source on or
// reorders a walk with no fresh sign-in. A source that needs an
// account starts off, since it works only once its token is saved.
var (
	coverOrderSetting = config.Setting{
		Key:         "DUBPLATE_PICTURES_COVER_ORDER",
		Kind:        config.KindList,
		Default:     strings.Join(coverSources, ","),
		Form:        listForm(coverSources),
		Apply:       config.ApplyNextOperation,
		Values:      coverSources,
		Description: "the order the library asks the cover sources in",
		Sensitivity: config.NotSensitive,
	}
	photoOrderSetting = config.Setting{
		Key:         "DUBPLATE_PICTURES_PHOTO_ORDER",
		Kind:        config.KindList,
		Default:     strings.Join(photoSources, ","),
		Form:        listForm(photoSources),
		Apply:       config.ApplyNextOperation,
		Values:      photoSources,
		Description: "the order the library asks the artist photo sources in",
		Sensitivity: config.NotSensitive,
	}
	coverSourcesSetting = config.Setting{
		Key:         "DUBPLATE_PICTURES_COVER_SOURCES",
		Kind:        config.KindList,
		Default:     "cover_art_archive,files",
		Form:        listForm(coverSources),
		Apply:       config.ApplyNextOperation,
		Values:      coverSources,
		Description: "the cover sources the library asks",
		Sensitivity: config.NotSensitive,
	}
	photoSourcesSetting = config.Setting{
		Key:         "DUBPLATE_PICTURES_PHOTO_SOURCES",
		Kind:        config.KindList,
		Default:     "wikimedia_commons",
		Form:        listForm(photoSources),
		Apply:       config.ApplyNextOperation,
		Values:      photoSources,
		Description: "the artist photo sources the library asks",
		Sensitivity: config.NotSensitive,
	}
)

// listForm is the accepted form a refusal of a list over names reports.
func listForm(names []string) string {
	return "source names from " + strings.Join(names, ", ") + ", comma-joined, each at most once"
}

// Register declares the picture-source settings on reg.
func Register(reg *config.Registry) {
	reg.AddSetting(coverOrderSetting)
	reg.AddSetting(photoOrderSetting)
	reg.AddSetting(coverSourcesSetting)
	reg.AddSetting(photoSourcesSetting)
}
