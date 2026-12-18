package subsonic

// mediaEndpoints serves audio. dubplate holds no radio station or
// podcast, so those lists are empty.
var mediaEndpoints = map[string]handler{
	"stream":   notYet,
	"download": notYet,

	"getInternetRadioStations": empty("internetRadioStations"),
	"getPodcasts":              empty("podcasts"),
	"getNewestPodcasts":        empty("newestPodcasts"),
}
