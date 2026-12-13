package pictures

import (
	"context"
	"fmt"
	"strings"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/settings"
	"github.com/glw907/dubplate/internal/store"
)

// The sources a cover or a photo may come from, in the order a walk
// asks them by default. A name an order omits ranks after the names it
// gives, in this order.
var (
	coverSources = []string{"cover_art_archive", "files", "discogs", "deezer", "spotify"}
	photoSources = []string{"wikimedia_commons", "discogs", "deezer", "spotify"}
)

// The picture-source settings. A source that needs an account starts
// off, since it works only once its token is saved.
var (
	coverOrderSetting   = sourceList("DUBPLATE_PICTURES_COVER_ORDER", "cover_art_archive,files,discogs,deezer,spotify", coverSources, "the order the library asks the cover sources in")
	photoOrderSetting   = sourceList("DUBPLATE_PICTURES_PHOTO_ORDER", "wikimedia_commons,discogs,deezer,spotify", photoSources, "the order the library asks the artist photo sources in")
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

// sourceLists are the four source lists in force, each as its names.
type sourceLists struct {
	coverOrder, photoOrder, coverOn, photoOn []string
}

// listsReader returns the reader of the source lists h holds. Its
// registry holds the picture settings alone, so it reads no other
// package's setting. Each list is its stored row's value, or its default
// when the store holds none, which is what the serve's settings reads
// answer once the seed has applied. A stored value the settings refuse
// is an error, and the walk waits for an admin to fix it rather than
// guess.
func listsReader(h *store.Handle) settings.Reader[sourceLists] {
	reg := config.NewRegistry()
	Register(reg)
	return func(ctx context.Context) (sourceLists, error) {
		ev, err := settings.Evaluate(ctx, h, reg, nil)
		if err != nil {
			return sourceLists{}, fmt.Errorf("read the picture settings: %w", err)
		}
		var l sourceLists
		for _, read := range []struct {
			key  string
			into *[]string
		}{
			{coverOrderSetting.Key, &l.coverOrder},
			{photoOrderSetting.Key, &l.photoOrder},
			{coverSourcesSetting.Key, &l.coverOn},
			{photoSourcesSetting.Key, &l.photoOn},
		} {
			if *read.into, err = inForce(reg, ev, read.key); err != nil {
				return sourceLists{}, err
			}
		}
		return l, nil
	}
}

// inForce returns key's list in force in ev.
func inForce(reg *config.Registry, ev settings.Evaluation, key string) ([]string, error) {
	s, ok := reg.Setting(key)
	if !ok {
		return nil, fmt.Errorf("%s: not a picture setting", key)
	}
	value := s.Default
	for _, o := range ev.Outcomes {
		if o.Key == key && o.Stored != nil {
			value = o.Stored.Value
		}
	}
	if err := s.Validate(value); err != nil {
		return nil, &settings.ReadError{Key: key, Err: err}
	}
	if value == "" {
		return nil, nil
	}
	return strings.Split(value, ","), nil
}
