package gentooling

import (
	"cmp"
	"strconv"
	"strings"
)

// RevisionText returns all explicit revision digits or the implicit zero.
func (v Version) RevisionText() string {
	if _, rev, ok := strings.Cut(v.Raw, "-r"); ok {
		return rev
	}
	if v.Revision != 0 {
		return strconv.Itoa(v.Revision)
	}
	return "0"
}

func digits(s string) (string, string) {
	i := 0
	for i < len(s) && asciiDigit(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

func validVersion(s string) bool {
	for {
		n, rest := digits(s)
		if n == "" {
			return false
		}
		s = rest
		if len(s) == 0 || s[0] != '.' {
			break
		}
		s = s[1:]
	}
	_, s = letter(s)
	for len(s) > 0 && s[0] == '_' {
		rank, _, rest := suffix(s)
		if rank == 0 {
			return false
		}
		s = rest
	}
	if s == "" {
		return true
	}
	if !strings.HasPrefix(s, "-r") {
		return false
	}
	n, tail := digits(s[2:])
	return n != "" && tail == ""
}

func compareNumeric(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if n := cmp.Compare(len(a), len(b)); n != 0 {
		return n
	}
	return strings.Compare(a, b)
}

func letter(s string) (byte, string) {
	if len(s) > 0 && s[0] >= 'a' && s[0] <= 'z' {
		return s[0], s[1:]
	}
	return 0, s
}

// An absent suffix sorts after _rc and before _p.
func suffix(s string) (int, string, string) {
	for i, token := range []string{"_alpha", "_beta", "_pre", "_rc", "_p"} {
		if rest, ok := strings.CutPrefix(s, token); ok {
			num, tail := digits(rest)
			if i == 4 {
				return 1, num, tail
			}
			return i - 4, num, tail
		}
	}
	return 0, "", s
}

// PMS 3.3, algorithms 3.1–3.6. For =* stop at the last specified
// component. A suffix type and its optional number count separately.
func compareBase(left, right *Version, prefix bool) int {
	a, _, _ := strings.Cut(left.Raw, "-r")
	b, _, _ := strings.Cut(right.Raw, "-r")
	for first := true; ; first = false {
		x, restA := digits(a)
		y, restB := digits(b)
		var order int
		if !first && (strings.HasPrefix(x, "0") || strings.HasPrefix(y, "0")) {
			order = strings.Compare(strings.TrimRight(x, "0"), strings.TrimRight(y, "0"))
		} else {
			order = compareNumeric(x, y)
		}
		if order != 0 {
			return order
		}
		if prefix && restB == "" {
			return 0
		}
		moreA, moreB := strings.HasPrefix(restA, "."), strings.HasPrefix(restB, ".")
		if moreA != moreB {
			if moreA {
				return 1
			}
			return -1
		}
		if !moreA {
			a, b = restA, restB
			break
		}
		a, b = restA[1:], restB[1:]
	}
	la, a := letter(a)
	lb, b := letter(b)
	if n := cmp.Compare(la, lb); n != 0 {
		return n
	}
	for a != "" || b != "" {
		if prefix && b == "" {
			return 0
		}
		ka, na, ra := suffix(a)
		kb, nb, rb := suffix(b)
		if n := cmp.Compare(ka, kb); n != 0 {
			return n
		}
		if ka == 0 {
			return strings.Compare(a, b)
		}
		if prefix && rb == "" && nb == "" {
			return 0
		}
		if n := compareNumeric(na, nb); n != 0 {
			return n
		}
		a, b = ra, rb
	}
	return 0
}
