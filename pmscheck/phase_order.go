package pmscheck

import "strings"

// PhaseOrderCase exercises the source sequences of PMS 9.2. In an empty,
// disposable root install each version of app-misc/probe in order, then
// unmerge the last one. Compare the lines in EROOT/pms-order with Trace.
// Observe pkg_pretend separately. It cannot write a marker or save state.
type PhaseOrderCase struct {
	EAPI     string   `json:"eapi"`
	Name     string   `json:"name"`
	Tests    bool     `json:"tests"`
	Recipe   string   `json:"ebuild"`
	Versions []string `json:"versions"`
	Trace    []string `json:"trace"`
}

// PhaseOrderCases covers install, upgrade, same-version reinstall, downgrade
// and removal with tests enabled, disabled by the user or restricted.
func PhaseOrderCases(api string) []PhaseOrderCase {
	var cases []PhaseOrderCase
	for _, name := range []string{"enabled", "disabled", "restricted"} {
		tc := PhaseOrderCase{EAPI: api, Name: name, Tests: name != "disabled", Versions: []string{"1-r1", "2", "2", "1-r1"}}
		tc.Recipe = "EAPI=" + api + "\n"
		if name == "restricted" {
			tc.Recipe += "RESTRICT=test\n"
		}
		tc.Recipe += phaseOrderRecipe
		build := "pkg_setup src_unpack src_prepare src_configure src_compile"
		if name == "enabled" {
			build += " src_test"
		}
		old := ""
		for _, version := range tc.Versions {
			for _, phase := range strings.Fields(build + " src_install pkg_preinst") {
				tc.Trace = append(tc.Trace, version+" "+phase)
			}
			if old != "" {
				tc.Trace = append(tc.Trace, old+" pkg_prerm", old+" pkg_postrm")
			}
			tc.Trace = append(tc.Trace, version+" pkg_postinst")
			old = version
		}
		tc.Trace = append(tc.Trace, old+" pkg_prerm", old+" pkg_postrm")
		cases = append(cases, tc)
	}
	return cases
}

const phaseOrderRecipe = `DESCRIPTION="Source phase order probe"
HOMEPAGE="https://example.org/"
LICENSE="MIT"
KEYWORDS="amd64"
SLOT=0
S=$WORKDIR

pkg_pretend() { probe_leak=yes; }
pkg_setup() {
	[[ ! ${probe_leak+x} ]] || die "pkg_pretend leaked"
	probe_trace=( "$PVR $EBUILD_PHASE_FUNC" )
}
src_unpack() { probe_trace+=( "$PVR $EBUILD_PHASE_FUNC" ); }
src_prepare() { probe_trace+=( "$PVR $EBUILD_PHASE_FUNC" ); default; }
src_configure() { probe_trace+=( "$PVR $EBUILD_PHASE_FUNC" ); }
src_compile() { probe_trace+=( "$PVR $EBUILD_PHASE_FUNC" ); }
src_test() { probe_trace+=( "$PVR $EBUILD_PHASE_FUNC" ); }
src_install() {
	probe_trace+=( "$PVR $EBUILD_PHASE_FUNC" )
	echo "$PVR" > payload || die
	insinto /usr/share/probe
	doins payload
}
pkg_preinst() {
	[[ $(<"$ED/usr/share/probe/payload") == "$PVR" ]] || die "bad staged image"
	printf '%s\n' "${probe_trace[@]}" "$PVR $EBUILD_PHASE_FUNC" >> "$EROOT/pms-order" || die
}
pkg_postinst() {
	[[ $(<"$EROOT/usr/share/probe/payload") == "$PVR" ]] || die "bad merged image"
	echo "$PVR $EBUILD_PHASE_FUNC" >> "$EROOT/pms-order" || die
}
pkg_prerm() { echo "$PVR $EBUILD_PHASE_FUNC" >> "$EROOT/pms-order" || die; }
pkg_postrm() { echo "$PVR $EBUILD_PHASE_FUNC" >> "$EROOT/pms-order" || die; }
`
