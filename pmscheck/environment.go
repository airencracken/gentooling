package pmscheck

import "strings"

// EnvironmentCase is an executable fixture for app-misc/state-probe-1.
// Defaults is appended to a minimal amd64 profile, Eclasses maps basenames
// to file contents. A successful src_install prints the final marker.
// The export is data only. Gentooling never executes these scripts.
type EnvironmentCase struct {
	EAPI        string            `json:"eapi"`
	ProfileEAPI string            `json:"profile_eapi"`
	Name        string            `json:"name"`
	Section     string            `json:"section"`
	Defaults    string            `json:"defaults"`
	Eclasses    map[string]string `json:"eclasses,omitempty"`
	Ebuild      string            `json:"ebuild"`
}

// EnvironmentCases returns independent ebuilds. Run each from pkg_setup
// through src_install in a fresh root. Neither a merge nor a fetch is needed.
func EnvironmentCases(api string) []EnvironmentCase {
	profile := map[string]string{"7": "9", "8": "7", "9": "8"}[api]
	if profile == "" {
		return nil
	}
	const header = `DESCRIPTION="PMS phase environment probe"
HOMEPAGE="https://example.org/"
SLOT="0"
KEYWORDS="amd64"
LICENSE="MIT"
SRC_URI=""
`
	const phases = `
pkg_setup() { check_entry pkg_setup setup; }
src_unpack() {
	mkdir -p "$S" || die
	check_entry src_unpack unpack
}
src_prepare() {
	eapply_user
	check_entry src_prepare prepare
}
src_configure() { check_entry src_configure configure; }
src_compile() { check_entry src_compile compile; }
src_install() {
	check_entry src_install install
	printf '%s\n' 'PMS_ENV_OK' || die
}
`
	var cases []EnvironmentCase
	add := func(name, section, defaults, global, check string, classes map[string]string) {
		ebuild := "EAPI=" + api + "\n" + header + global + "\ncheck_entry() {\n\tprintf 'PMS_ENV_PHASE %s\\n' \"$1\" || die\n" + strings.TrimSpace(check) + "\n}\n" + phases
		cases = append(cases, EnvironmentCase{api, profile, name, section, defaults, classes, ebuild})
	}
	add("ordinary", "5.3.2", `PROBE_BASE="alpha beta"
PROBE_COPY="before $PROBE_BASE after"
PROBE_BASE="changed"
PROBE_BLANK=""
`, "", `
	[[ $PROBE_COPY == "before alpha beta after" && $PROBE_BASE == changed && -v PROBE_BLANK && -z $PROBE_BLANK ]] || die "ordinary shell $1"
	[[ $(printenv PROBE_COPY) == "$PROBE_COPY" && $(printenv PROBE_BASE) == changed ]] || die "ordinary child $1"
	printenv PROBE_BLANK >/dev/null || die "empty child $1"
`, nil)
	add("unset", "5.3.2", `ENV_UNSET="PROBE_FILTER"
PROBE_FILTER="not for the ebuild"
`, `[[ ! -v PROBE_FILTER ]] || die "unset global"`, `
	[[ ! -v PROBE_FILTER ]] || die "unset shell $1"
	if printenv PROBE_FILTER >/dev/null; then die "unset child $1"; fi
`, nil)
	add("forbidden", "11.1", `GZIP="bad"
BZIP="bad"
BZIP2="bad"
CDPATH="bad"
GREP_COLOR="bad"
GREP_OPTIONS="bad"
GLOBIGNORE="bad"
`, "", `
	local name
	for name in GZIP BZIP BZIP2 CDPATH GREP_COLOR GREP_OPTIONS GLOBIGNORE; do
		[[ ! -v $name ]] || die "forbidden shell $name $1"
		if printenv "$name" >/dev/null; then die "forbidden child $name $1"; fi
	done
`, nil)
	add("profile", "11.1", `CONFIG_PROTECT="/etc"
PROBE_OTHER="ordinary"
`, "", `
	[[ $ARCH == amd64 ]] || die "profile ARCH $1"
	[[ " $CONFIG_PROTECT " == *" /etc "* ]] || die "profile CONFIG_PROTECT $1"
	[[ $(printenv PROBE_OTHER) == ordinary ]] || die "profile ordinary child $1"
	local name
	for name in ARCH CONFIG_PROTECT; do
		if [[ $EAPI == 9 ]]; then
			if printenv "$name" >/dev/null; then die "profile export $name $1"; fi
		else
			[[ $(printenv "$name") == "${!name}" ]] || die "profile missing $name $1"
		fi
	done
`, nil)
	add("identity", "11.1", "", "", `
	[[ $EBUILD_PHASE_FUNC == "$1" && $EBUILD_PHASE == "$2" ]] || die "phase name $1"
	[[ $CATEGORY == app-misc && $PN == state-probe && $P == state-probe-1 && $PF == "$P" && $PV == 1 && $PR == r0 && $PVR == 1 ]] || die "package identity $1"
	local name
	for name in CATEGORY PN P PF PV PR PVR EBUILD_PHASE EBUILD_PHASE_FUNC USE; do
		[[ -v $name ]] || die "identity shell $name $1"
		if [[ $EAPI == 9 ]]; then
			if printenv "$name" >/dev/null; then die "identity exported $name $1"; fi
		else
			printenv "$name" >/dev/null && [[ $(printenv "$name") == "${!name}" ]] || die "identity child $name $1"
		fi
	done
`, nil)
	add("roots", "11.1", "", "", `
	local name
	for name in HOME TMPDIR BROOT SYSROOT ESYSROOT; do
		[[ -v $name ]] && printenv "$name" >/dev/null && [[ $(printenv "$name") == "${!name}" ]] || die "root export $name $1"
	done
`, nil)
	add("eclasses", "7.4", "", `[[ ! -v ECLASS ]] || die "initial ECLASS"
inherit outerenv
[[ ! -v ECLASS ]] || die "final ECLASS"`, `
	[[ ! -v ECLASS && " $INHERITED " == *" outerenv "* && " $INHERITED " == *" innerenv "* ]] || die "inheritance $1"
	if [[ $EAPI == 9 ]]; then
		local name
		for name in ECLASS INHERITED DEFINED_PHASES; do
			if printenv "$name" >/dev/null; then die "magic export $name $1"; fi
		done
	fi
`, map[string]string{
		"outerenv": `[[ $ECLASS == outerenv ]] || die "outer"
inherit innerenv
[[ $ECLASS == outerenv ]] || die "outer restored"
`,
		"innerenv": `[[ $ECLASS == innerenv ]] || die "inner"
if [[ $EAPI == 9 && ${ECLASS@a} == *x* ]]; then die "ECLASS exported"; fi
`,
	})
	add("external", "11.1", "", "", `
	if [[ $1 == src_install ]]; then
		printf 'payload\n' >probe || die
		insinto /usr/share/state-probe
		command doins probe || die "doins execution"
		[[ $(<"$ED/usr/share/state-probe/probe") == payload ]] || die "doins output"
		if [[ $EAPI == 9 ]] && printenv ED >/dev/null; then die "image export"; fi
	fi
`, nil)
	return cases
}
