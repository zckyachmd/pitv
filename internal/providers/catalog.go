// Package providers owns the server-side application allowlist and launch
// policy. Runtime process lifecycle stays with the daemon supervisor.
package providers

import "sort"

// Policy contains the browser settings selected for an allowlisted provider.
type Policy struct {
	URL   string
	UA    string
	H264  bool
	Input string
}

const tvUA = "Mozilla/5.0 (PlayStation; PlayStation 4/12.00) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.0 Safari/605.1.15"

var catalog = map[string]Policy{
	"youtube":    {URL: "https://www.youtube.com/tv", UA: tvUA, H264: true, Input: "dpad"},
	"jellyfin":   {H264: true, Input: "dpad"},
	"plex":       {URL: "https://app.plex.tv/desktop/", H264: true, Input: "dpad"},
	"spotify":    {URL: "https://open.spotify.com", Input: "trackpad"},
	"netflix":    {URL: "https://www.netflix.com", Input: "trackpad"},
	"prime":      {URL: "https://www.primevideo.com", Input: "trackpad"},
	"disney":     {URL: "https://www.disneyplus.com", Input: "trackpad"},
	"max":        {URL: "https://play.max.com", Input: "trackpad"},
	"peacock":    {URL: "https://www.peacocktv.com/watch/home", Input: "trackpad"},
	"hulu":       {URL: "https://www.hulu.com", Input: "trackpad"},
	"yt-tv":      {URL: "https://www.youtube.com/tv#/watch?v=aqz-KE-bpKQ", UA: tvUA, H264: true},
	"yt-desktop": {URL: "https://www.youtube.com/watch?v=aqz-KE-bpKQ", H264: true},
	"blank":      {URL: "about:blank"},
	"gpu":        {URL: "chrome://gpu"},
}

// Lookup returns a copy of the policy for an allowlisted provider.
func Lookup(id string) (Policy, bool) {
	policy, ok := catalog[id]
	return policy, ok
}

// IDs returns the provider IDs in stable order for views and contract tests.
func IDs() []string {
	ids := make([]string, 0, len(catalog))
	for id := range catalog {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
