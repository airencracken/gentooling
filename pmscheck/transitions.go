package pmscheck

import "strings"

// TransitionCase exercises PMS sections 4.4.4, 9.2, 11.1 and 11.2. Install the
// source package or its binary in a separate root before applying Updates.
// Expect Trace once per installed hook, with the phase name appended.
type TransitionCase struct {
	EAPI    string `json:"eapi"`
	Name    string `json:"name"`
	CPV     string `json:"cpv"`
	Recipe  string `json:"ebuild"`
	Updates string `json:"profiles/updates/1Q-2026"`
	Result  string `json:"result_cpv"`
	Trace   string `json:"trace_prefix"`
}

// TransitionCases separates category and name changes and checks an ordered
// chain. All cases preserve a nonzero revision and an ordinary exported value.
func TransitionCases() []TransitionCase {
	var cases []TransitionCase
	for _, api := range []string{"7", "8", "9"} {
		for _, move := range []struct{ name, category, pn, updates string }{
			{"category", "app-test", "probe", "move app-misc/probe app-test/probe\n"},
			{"name", "app-misc", "new-probe", "move app-misc/probe app-misc/new-probe\n"},
			{"chain", "app-test", "new-probe", "move app-misc/probe app-test/bridge\nmove app-test/bridge app-test/new-probe\n"},
		} {
			p := move.pn + "-1.2"
			pf := p + "-r3"
			cases = append(cases, TransitionCase{EAPI: api, Name: move.name, CPV: "app-misc/probe-1.2-r3",
				Recipe: "EAPI=" + api + "\n" + transitionRecipe, Updates: move.updates, Result: move.category + "/" + pf,
				Trace: strings.Join([]string{"PMS_MOVE", move.category, move.pn, p, pf, "1.2", "r3", "1.2-r3", "app-misc/probe-1.2-r3"}, " ")})
		}
	}
	return cases
}

const transitionRecipe = `DESCRIPTION="Installed identity probe"
HOMEPAGE="https://example.org/"
LICENSE="MIT"
SLOT=0
KEYWORDS="amd64"
IUSE="selected other"
S=$WORKDIR
check_selection() {
	use selected && use amd64 && ! use other || die "changed USE: $USE"
	[[ $EPREFIX == "$built_prefix" ]] || die "changed EPREFIX"
}
pkg_setup() {
	if [[ $MERGE_TYPE == binary ]]; then
		check_selection
		[[ $ROOT != "$built_root" ]] || die "stale binary ROOT"
	else
		built_root=$ROOT
		built_prefix=$EPREFIX
		check_selection
	fi
	install_root=$ROOT
}
src_install() {
	export ORIGINAL_ID="$CATEGORY/$PF"
	echo installed > transition-file || die
	insinto /usr/share
	doins transition-file
}
pkg_preinst() {
	check_selection
	[[ $ROOT == "$install_root" && $EROOT == "$ROOT$EPREFIX" ]] || die "wrong target"
	[[ $ED == "$D$EPREFIX" && -f $ED/usr/share/transition-file ]] || die "wrong image"
	before_image=$D
}
pkg_postinst() {
	check_selection
	[[ $EAPI == 9 || ( $D == "$before_image" && $ED == "$D$EPREFIX" ) ]] || die "changed image"
	[[ $EROOT == "$install_root$EPREFIX" && -f $EROOT/usr/share/transition-file ]] || die "missing payload"
	installed_root=$ROOT
}
report_move() {
	check_selection
	[[ $ROOT == "$installed_root" && $EROOT == "$ROOT$EPREFIX" ]] || die "wrong installed root"
	[[ $(printenv ORIGINAL_ID) == "$ORIGINAL_ID" ]] || die "lost exported identity"
	printf 'PMS_MOVE %s %s %s %s %s %s %s %s %s\n' "$CATEGORY" "$PN" "$P" "$PF" "$PV" "$PR" "$PVR" "$ORIGINAL_ID" "$EBUILD_PHASE_FUNC"
}
pkg_info() { report_move; }
pkg_config() { report_move; }
pkg_prerm() { report_move; }
pkg_postrm() { report_move; }
`
