package gentooling

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateHomepage(t *testing.T) {
	const url = "https://one.invalid/a(1)?"
	domain := map[string]bool{"x": false}
	for _, api := range []string{"7", "8", "9"} {
		t.Run(api, func(t *testing.T) {
			group := "x? ( !x? ( " + url + " ) )"
			for _, raw := range []string{"", url, url + "\thttps://two.invalid"} {
				if err := ValidateHomepage(raw, api, domain); err != nil {
					t.Error(err)
				}
			}
			for _, raw := range []string{group, "( " + url + " )", strings.Repeat("( ", 2048) + url + strings.Repeat(" )", 2048)} {
				if err := ValidateHomepage(raw, api, domain); (err == nil) != (api != "9") {
					t.Errorf("group: %v", err)
				}
			}
			if err := ValidateHomepage("file:///path", api, domain); (err == nil) != (api == "9") {
				t.Errorf("empty authority: %v", err)
			}
			if err := ValidateHomepage("mailto:test@example.org", api, domain); (err == nil) != (api == "9") {
				t.Errorf("scheme: %v", err)
			}
			for _, raw := range []string{"( )", "x?", "x? " + url, "x?( " + url + " )", "x? ( )", "( ( ) )", "!x? ( " + url, "x? ( bad? ( " + url + " ) )", url + " )", "|| ( " + url + " )", url + " -> file", "filename", "https://", "1bad://host"} {
				if err := ValidateHomepage(raw, api, domain); !errors.Is(err, ErrInvalidData) {
					t.Errorf("accepted %q: %v", raw, err)
				}
			}
		})
	}
	if ValidateHomepage("x? ( "+url+" )", "8", nil) != nil || ValidateHomepage(url, "10", nil) == nil {
		t.Fatal("deferred flag check or unsupported EAPI")
	}
}
