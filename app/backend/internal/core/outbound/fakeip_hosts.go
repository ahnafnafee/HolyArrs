package outbound

// fakeIPHosts are the built-in HTTPS hosts for details, pictures and update
// checks, the only names EnvAllowFakeIP covers. Exact names only: never add
// a pattern or a name an owner or an answer can choose.
var fakeIPHosts = map[string]bool{
	"api.holyarrs.com": true, "holyarrs-api.coderluii.dev": true, "updates.holyarrs.com": true,
	"api.themoviedb.org": true, "image.tmdb.org": true,
	"api.tvmaze.com": true, "static.tvmaze.com": true,
	"api4.thetvdb.com": true, "artworks.thetvdb.com": true,
	"webservice.fanart.tv": true, "assets.fanart.tv": true,
	"api.mdblist.com": true, "www.omdbapi.com": true,
	"musicbrainz.org": true, "api.deezer.com": true, "en.wikipedia.org": true,
	"api.github.com": true, "github.com": true, "objects.githubusercontent.com": true, "release-assets.githubusercontent.com": true,
}
