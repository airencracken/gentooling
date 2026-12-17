package gentooling

import (
	"fmt"
	"strings"
)

// ValidateHomepage checks HOMEPAGE for EAPI 7, 8 or 9 without opening any
// links. In 7 and 8 all-of and USE-conditional groups are permitted. A nil
// domain defers membership checks until IUSE_EFFECTIVE is available.
func ValidateHomepage(raw, api string, domain map[string]bool) error {
	if api != "7" && api != "8" && api != "9" {
		return fmt.Errorf("%w: unsupported HOMEPAGE EAPI %q", ErrInvalidData, api)
	}
	depth := 0
	pending, empty := false, false
	for token := range strings.FieldsSeq(raw) {
		if pending && token != "(" {
			return fmt.Errorf("%w: expected '(' in HOMEPAGE", ErrInvalidData)
		}
		switch {
		case api != "9" && token == "(":
			depth++
			pending, empty = false, true
		case api != "9" && token == ")":
			if depth == 0 || empty {
				return fmt.Errorf("%w: unexpected ')' or empty group in HOMEPAGE", ErrInvalidData)
			}
			depth--
		case api != "9" && strings.HasSuffix(token, "?") && !strings.Contains(token, ":"):
			flag := strings.TrimPrefix(strings.TrimSuffix(token, "?"), "!")
			if !ValidUseName(flag) {
				return fmt.Errorf("%w: invalid HOMEPAGE condition %.96q", ErrInvalidData, token)
			}
			if _, ok := domain[flag]; domain != nil && !ok {
				return fmt.Errorf("%w: HOMEPAGE flag %.96q absent from IUSE_EFFECTIVE", ErrInvalidData, flag)
			}
			pending = true
		default:
			if !homepageURI(token, api) {
				return fmt.Errorf("%w: invalid HOMEPAGE URI %.96q", ErrInvalidData, token)
			}
			empty = false
		}
	}
	if pending || depth != 0 {
		return fmt.Errorf("%w: incomplete HOMEPAGE group", ErrInvalidData)
	}
	return nil
}

// Check the scheme and the earlier editions' host form. Parentheses and
// question marks inside a URI remain data, including a trailing question mark.
func homepageURI(token, api string) bool {
	scheme, rest, ok := strings.Cut(token, ":")
	if !ok || scheme == "" || rest == "" || strings.IndexByte(token, 0) >= 0 {
		return false
	}
	for i, r := range scheme {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			continue
		}
		if i == 0 || !(r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.') {
			return false
		}
	}
	host, hierarchical := strings.CutPrefix(rest, "//")
	if api == "9" && strings.HasPrefix(host, "/") {
		return true // A URI can have an empty authority, as in file:///path.
	}
	if !hierarchical {
		return api == "9"
	}
	return host != "" && !strings.ContainsAny(host[:1], "/?#")
}
