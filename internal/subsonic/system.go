package subsonic

import "github.com/glw907/dubplate/internal/opensubsonic"

// extensionsMethod is the one method that answers without a credential.
const extensionsMethod = "getOpenSubsonicExtensions"

// systemEndpoints answers the server's own state. getOpenSubsonicExtensions
// is answered before authentication, so it has no row here.
var systemEndpoints = map[string]handler{
	"ping":       ping,
	"getLicense": getLicense,
}

func ping(c *call) { c.reply(opensubsonic.Payload{}) }

func getLicense(c *call) {
	c.reply(opensubsonic.Payload{Name: "license", Value: opensubsonic.License{Valid: true}})
}

// extensions is the declared list, which equals what is implemented:
// apiKeyAuthentication alone. formPost and transcodeOffset are not
// declared (record 0085).
var extensions = []opensubsonic.Extension{{Name: "apiKeyAuthentication", Versions: []int{1}}}

func getOpenSubsonicExtensions(c *call) {
	c.reply(opensubsonic.Payload{Name: "openSubsonicExtensions", Value: extensions})
}
