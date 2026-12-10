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

// The picture-source settings. A source that needs an account starts
// off, since it works only once its token is saved.
var (
	coverOrderSetting   = sourceList("DUBPLATE_PICTURES_COVER_ORDER", "cover_art_archive,files,discogs,deezer", coverSources, "the order the library asks the cover sources in")
	photoOrderSetting   = sourceList("DUBPLATE_PICTURES_PHOTO_ORDER", "wikimedia_commons,discogs,deezer", photoSources, "the order the library asks the artist photo sources in")
	coverSourcesSetting = sourceList("DUBPLATE_PICTURES_COVER_SOURCES", "cover_art_archive,files", coverSources, "the cover sources the library asks")
	photoSourcesSetting = sourceList("DUBPLATE_PICTURES_PHOTO_SOURCES", "wikimedia_commons", photoSources, "the artist photo sources the library asks")
)

// sourceList declares a list setting over sources, read at the next
// operation. None is sensitive, so an admin turns a source on or
// reorders a walk with no fresh sign-in.
func sourceList(key, def string, sources []string, description string) config.Setting {
	return config.Setting{
		Key:         key,
		Kind:        config.KindList,
		Default:     def,
		Form:        "source names from " + strings.Join(sources, ", ") + ", comma-joined, each at most once",
		Apply:       config.ApplyNextOperation,
		Values:      sources,
		Description: description,
		Sensitivity: config.NotSensitive,
	}
}

// Register declares the picture-source settings on reg.
func Register(reg *config.Registry) {
	reg.AddSetting(coverOrderSetting)
	reg.AddSetting(photoOrderSetting)
	reg.AddSetting(coverSourcesSetting)
	reg.AddSetting(photoSourcesSetting)
}
