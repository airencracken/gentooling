package gentooling

import (
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidData = errors.New("gentooling: invalid data")

// PackageID is the stable identity of one package version.
type PackageID struct {
	Category   string
	Name       string
	Version    string
	Slot       string
	Subslot    string
	Repository string
}

func (p PackageID) CP() string {
	return p.Category + "/" + p.Name
}

func (p PackageID) CPV() string {
	return p.CP() + "-" + p.Version
}

// ParsePackageID parses a category/package-version identity. It deliberately
// does not accept dependency atom operators.
func ParsePackageID(value string) (PackageID, error) {
	category, name, version, err := SplitCPV(value)
	if err != nil {
		return PackageID{}, err
	}
	if version == "" {
		return PackageID{}, fmt.Errorf("%w: package identity %q", ErrInvalidData, value)
	}
	return PackageID{Category: category, Name: name, Version: version}, nil
}

// SplitCPV separates a category/package with an optional version and revision.
// It rejects atom operators, slots, repository qualifiers and USE constraints.
// Use ParsePackageID when a version is required.
func SplitCPV(value string) (category, name, version string, err error) {
	category, pf, ok := strings.Cut(value, "/")
	if ok && ValidCategoryName(category) {
		name, version = splitVersion(pf)
		if ValidPackageName(name) {
			return category, name, version, nil
		}
	}
	return "", "", "", fmt.Errorf("%w: package identity %q", ErrInvalidData, value)
}

// Only the revision can introduce a second hyphen in a version. Check
// that one possible suffix instead of retrying every hyphen in a name.
func splitVersion(pf string) (string, string) {
	i := strings.LastIndexByte(pf, '-')
	if i >= 0 && strings.HasPrefix(pf[i:], "-r") {
		i = strings.LastIndexByte(pf[:i], '-')
	}
	if i < 0 || !validVersion(pf[i+1:]) {
		return pf, ""
	}
	return pf[:i], pf[i+1:]
}

func asciiDigit(c byte) bool  { return c >= '0' && c <= '9' }
func asciiLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

func validName(s, extra string) bool {
	if s == "" || !(asciiLetter(s[0]) || asciiDigit(s[0]) || s[0] == '_') {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !asciiLetter(c) && !asciiDigit(c) && c != '_' && c != '-' && strings.IndexByte(extra, c) < 0 {
			return false
		}
	}
	return true
}

// ValidCategoryName implements PMS 3.1.1.
func ValidCategoryName(name string) bool { return validName(name, "+.") }

// ValidPackageName checks a single unqualified name without a version.
func ValidPackageName(name string) bool {
	_, version := splitVersion(name)
	return version == "" && validName(name, "+")
}

// ValidSlotName checks one slot or subslot, without the separator.
func ValidSlotName(name string) bool { return validName(name, "+.") }

// ValidUseName checks a flag without IUSE defaults or USE operators.
func ValidUseName(name string) bool { return validName(name, "+@") && name[0] != '_' }

// ValidRepositoryName includes the package name restriction in PMS 3.1.5.
func ValidRepositoryName(name string) bool {
	_, version := splitVersion(name)
	return version == "" && validName(name, "")
}

// ValidEclassName checks a file stem under PMS 9 section 3.1.6.
func ValidEclassName(name string) bool {
	return validName(name, ".") && !asciiDigit(name[0]) && name != "default"
}

// ValidLicenseName checks one LICENSE leaf.
func ValidLicenseName(name string) bool { return validName(name, "+.") }

// ValidKeywordName checks a bare keyword without selection prefixes.
func ValidKeywordName(name string) bool { return validName(name, "") }

// ValidEAPIName checks spelling only. Support requires an exact lookup.
func ValidEAPIName(name string) bool { return validName(name, "+.") }
