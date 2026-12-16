package gentooling

import (
	"fmt"
	"slices"
	"strings"
)

// ProfileShellVariables returns the profile controls that stay in the ebuild
// shell, without an export attribute (PMS 5.3.2, 11.1). Use the ebuild EAPI
// and the effective profile before ENV_UNSET removes the group declarations.
// The result contains names only. It must not create unset variables.
func ProfileShellVariables(ebuildEAPI string, values map[string]string) ([]string, error) {
	features := LookupEAPI(ebuildEAPI)
	if !features.Known {
		return nil, fmt.Errorf("unknown ebuild EAPI %q", ebuildEAPI)
	}
	if !features.ShellOnlyVariables {
		return nil, nil
	}
	names := []string{"ARCH", "CONFIG_PROTECT", "CONFIG_PROTECT_MASK", "USE", "USE_EXPAND", "USE_EXPAND_UNPREFIXED", "USE_EXPAND_HIDDEN", "USE_EXPAND_IMPLICIT", "IUSE_IMPLICIT", "ENV_UNSET"}
	for _, key := range []string{"USE_EXPAND", "USE_EXPAND_UNPREFIXED", "USE_EXPAND_IMPLICIT"} {
		for _, name := range strings.Fields(values[key]) {
			if !validConfigName(name) {
				return nil, fmt.Errorf("invalid USE_EXPAND group %q in %s", name, key)
			}
			if key == "USE_EXPAND_IMPLICIT" {
				name = "USE_EXPAND_VALUES_" + name
			}
			switch name {
			case "HOME", "TMPDIR", "BROOT", "ESYSROOT", "SYSROOT":
				continue
			}
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// ExcludePhaseVariable identifies incoming settings that must be absent
// when starting an EAPI 7, 8 or 9 ebuild (PMS 11.1, 11.1.1). Apply ENV_UNSET
// separately. Do not filter exports made by the ebuild between its phases.
func ExcludePhaseVariable(name string) bool {
	switch name {
	case "GZIP", "BZIP", "BZIP2", "CDPATH", "GREP_OPTIONS", "GREP_COLOR", "GLOBIGNORE",
		"IUSE_EFFECTIVE", "IUSE_REFERENCEABLE", "DESTTREE", "INSDESTTREE":
		return true
	}
	return false
}
