package pmscheck

// FetchCase describes a disposable source download. Substitute the local
// HTTP server for {server}. Requests records one reference strategy, not
// a mandatory choice of mirror layout, scheduling or retry count.
type FetchCase struct {
	EAPI              string            `json:"eapi"`
	Name              string            `json:"name"`
	Arch              string            `json:"arch"`
	Use               map[string]bool   `json:"use"`
	SrcURI            string            `json:"src_uri"`
	Restrict          string            `json:"restrict"`
	Mirror            string            `json:"mirror"`
	ThirdPartyMirrors string            `json:"thirdpartymirrors"`
	Manifest          map[string]string `json:"manifest_bytes"`
	Initial           map[string]string `json:"initial"`
	Responses         map[string]string `json:"responses"`
	Requests          []string          `json:"reference_requests"`
	Files             map[string]string `json:"files"`
	Outcome           string            `json:"outcome"`
}

// FetchCases exercises SRC_URI and RESTRICT in PMS 7 sections 8.2.8 and 8.2.10
// and PMS 8 and 9 sections 7.3.2 and 7.3.6. Unknown request targets return 404.
func FetchCases() []FetchCase {
	var cases []FetchCase
	const (
		origin = "{server}/origin"
		source = origin + "/original.tar -> saved.tar"
		named  = "mirror://group/project/v%201/original.tar?dl=1 -> saved.tar"
		// First byte of the BLAKE2b-512 digest of "saved.tar".
		hashed = "/auto/distfiles/31/saved.tar"
		flat   = "/auto/distfiles/saved.tar"
		first  = "/one/project/v%201/original.tar?dl=1"
		second = "/two/project/v%201/original.tar?dl=1"
	)
	for _, api := range []string{"7", "8", "9"} {
		add := func(name, uri, restrict string, requests ...string) *FetchCase {
			tc := FetchCase{EAPI: api, Name: name, Arch: "amd64", Use: map[string]bool{},
				SrcURI: uri, Restrict: restrict, Mirror: "{server}/auto",
				ThirdPartyMirrors: "group {server}/one/ {server}/two\n",
				Manifest:          map[string]string{"saved.tar": "good"}, Initial: map[string]string{},
				Responses: map[string]string{}, Requests: requests, Outcome: "ok", Files: map[string]string{"saved.tar": "good"}}
			if len(requests) > 0 {
				tc.Responses[requests[len(requests)-1]] = "good"
			}
			cases = append(cases, tc)
			return &cases[len(cases)-1]
		}
		for _, on := range []bool{true, false} {
			name := "use-off"
			if on {
				name = "use-on"
			}
			tc := add(name, origin+"/base.tar docs? ( !minimal? ( "+source+" ) ) !docs? ( "+origin+"/small.tar )", "mirror", "/origin/base.tar")
			tc.Use["docs"] = on
			tc.Manifest["base.tar"] = "base"
			tc.Manifest["small.tar"] = "small"
			tc.Responses["/origin/base.tar"] = "base"
			tc.Files["base.tar"] = "base"
			if on {
				tc.Requests = append(tc.Requests, "/origin/original.tar")
				tc.Responses["/origin/original.tar"] = "good"
			} else {
				delete(tc.Files, "saved.tar")
				tc.Files["small.tar"] = "small"
				tc.Requests = append(tc.Requests, "/origin/small.tar")
				tc.Responses["/origin/small.tar"] = "small"
			}
		}
		add("arch-restrict", source, "amd64? ( mirror )", "/origin/original.tar")
		add("full-uri", origin+"/v%201/a(b)?key=one%2Ftwo&dl=1 -> saved.tar", "mirror", "/origin/v%201/a(b)?key=one%2Ftwo&dl=1")
		add("implicit-rename", source, "", hashed)
		add("named-rename", named, "mirror", first)
		add("named-fallback", named, "mirror", first, second).Responses[first] = "evil"
		add("mirror-failure", source, "", hashed, flat, "/origin/original.tar").Responses[hashed] = "evil"
		tc := add("all-fail", source, "", hashed, flat, "/origin/original.tar")
		tc.Responses["/origin/original.tar"] = "evil"
		tc.Files = map[string]string{}
		tc.Outcome = "failure"
		tc = add("manual", source, "amd64? ( fetch )")
		tc.Files = map[string]string{}
		tc.Outcome = "manual"
		add("verified", source, "fetch").Initial["saved.tar"] = "good"
		for _, override := range []string{"fetch", "mirror"} {
			target := "/origin/original.tar"
			if override == "mirror" {
				target = hashed
			}
			tc = add("selective-"+override, origin+"/forbidden -> saved.tar "+override+"+"+source, "fetch", target)
			if api == "7" {
				tc.Outcome = "invalid"
				tc.Files = map[string]string{}
				tc.Requests = nil
			}
		}
		tc = add("inactive-exception", source+" docs? ( mirror+"+origin+"/forbidden -> saved.tar )", "fetch")
		tc.Files = map[string]string{}
		tc.Outcome = "manual"
		if api == "7" {
			tc.Outcome = "invalid"
		}
	}
	return cases
}
