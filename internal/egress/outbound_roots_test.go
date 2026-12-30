package egress

import "testing"

// A root-site declaration is a value, not permission for every path: only
// the site's own request prefixes (icon, plugin market, update feed, docs)
// let their subpaths through.
func TestAllowedMatchesKeepsRootSiteExact(t *testing.T) {
	for _, u := range []string{
		"https://usemagpie.ai",
		"https://www.usemagpie.ai",
		"https://api.anthropic.com/cdn-cgi/trace",
		"https://usemagpie.ai/api/icon/foo.png",
		"https://usemagpie.ai/api/plugins/readme",
		"https://usemagpie.ai/docs/warning",
	} {
		if !allowedMatches(u) {
			t.Errorf("%s should be allowed", u)
		}
	}
	for _, u := range []string{
		"https://usemagpie.ai/api/report",
		"https://usemagpie.ai/other",
		"https://usemagpie.ai.evil.example/",
		"https://www.usemagpie.ai/api/report",
		"https://api.anthropic.com/other",
		"https://raw.githubusercontent.com/magpie-community/plugins-evil/x",
	} {
		if allowedMatches(u) {
			t.Errorf("%s should not be allowed", u)
		}
	}
}
