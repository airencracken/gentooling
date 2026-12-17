package pmscheck

// InstalledStateCase describes a two-version PMS §9.1 exercise in a disposable
// root. Install probe-1, delete its repository files, then add CurrentOnly to
// the manager configuration. Call info twice (if supported), configure, and
// replace with probe-2. Compare the trace relative to EROOT and the info text.
type InstalledStateCase struct {
	EAPI        string            `json:"eapi"`
	Recipe      string            `json:"app-misc/probe/probe-1.ebuild"`
	Eclass      string            `json:"eclass/savedstate.eclass"`
	Replacement string            `json:"app-misc/probe/probe-2.ebuild"`
	CurrentOnly map[string]string `json:"current_only"`
	Info        string            `json:"info_line"`
	Trace       string            `json:"var/tmp/state-trace"`
}

// InstalledStateCases returns independent source inputs for each EAPI.
func InstalledStateCases() []InstalledStateCase {
	var cases []InstalledStateCase
	for _, api := range []string{"7", "8", "9"} {
		base := "EAPI=" + api + `
DESCRIPTION="Installed environment probe"
HOMEPAGE="https://example.org/"
LICENSE="MIT"
SLOT="0"
KEYWORDS="amd64"
S=${WORKDIR}
src_install() {
	echo "${PV}" > payload || die
	insinto /usr/share
	doins payload
	state_cookie="built-${PV}"
}
`
		cases = append(cases, InstalledStateCase{
			EAPI:        api,
			CurrentOnly: map[string]string{"BUILD_STATE_FRESH": "today"},
			Info:        "STATE_INFO installed-1",
			Trace:       "config installed-1\nprerm installed-1\npostrm departing-1\n",
			Replacement: base,
			Eclass: `savedstate_verify() {
	[[ $PV == 1 && $state_cookie == "$1-1" ]] || die "wrong state: $PV $state_cookie"
	[[ ! -v BUILD_STATE_FRESH ]] || die "current configuration leaked"
}
savedstate_record() {
	printf '%s %s\n' "$EBUILD_PHASE" "$state_cookie" >> "${EROOT}/var/tmp/state-trace" || die
}
`,
			Recipe: base + `inherit savedstate
pkg_postinst() {
	[[ $state_cookie == built-1 ]] || die "lost build state"
	state_cookie=installed-1
	echo "STATE_ID $CATEGORY/$PF $PN $P $PV $PR $PVR"
}
pkg_info() {
	savedstate_verify installed
	echo "STATE_INFO $state_cookie"
	echo "STATE_ID $CATEGORY/$PF $PN $P $PV $PR $PVR"
	state_cookie=info
}
pkg_config() {
	savedstate_verify installed
	savedstate_record
	state_cookie=config
}
pkg_prerm() {
	savedstate_verify installed
	savedstate_record
	state_cookie=departing-1
}
pkg_postrm() {
	savedstate_verify departing
	savedstate_record
}
`,
		})
	}
	return cases
}
