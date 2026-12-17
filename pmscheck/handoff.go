package pmscheck

// HandoffCase is an interoperability exercise, separate from PMS conformance.
// The first manager installs 1, the second upgrades to 2, the first
// downgrades to 1 and the second removes 1. Arise applies moves for pkgcore.
type HandoffCase struct {
	EAPI   string `json:"eapi"`
	First  string `json:"first"`
	Second string `json:"second"`
	Recipe string `json:"ebuild"`
	Update string `json:"profiles/updates/1Q-2026"`
}

func HandoffCases() []HandoffCase {
	return handoffCases("emerge")
}

// PkgcoreHandoffCases uses the same payload and hooks with pmerge as the peer.
func PkgcoreHandoffCases() []HandoffCase {
	return handoffCases("pmerge")
}

func handoffCases(peer string) []HandoffCase {
	var cases []HandoffCase
	for _, api := range []string{"7", "8", "9"} {
		for _, pair := range [][2]string{{"arise", peer}, {peer, "arise"}} {
			cases = append(cases, HandoffCase{EAPI: api, First: pair[0], Second: pair[1],
				Recipe: "EAPI=" + api + "\n" + handoffRecipe,
				Update: "move app-misc/handoff app-test/moved-handoff\n"})
		}
	}
	return cases
}

const handoffRecipe = `DESCRIPTION="Cross-manager transaction probe"
HOMEPAGE="https://example.org/"
LICENSE="MIT"
SLOT=0
KEYWORDS="amd64"
IUSE="selected"
S=$WORKDIR
src_install() {
	use selected || die "missing selected USE"
	export HANDOFF_ORIGIN="$CATEGORY/$PF"
	echo "$PV" > payload || die
	insinto /opt/handoff
	doins payload
	newins payload "only-$PV"
	dosym payload /opt/handoff/current
	insinto /etc
	newins payload handoff.conf
}
handoff_record() {
	printf '%s %s %s %s\n' "$EBUILD_PHASE_FUNC" "$CATEGORY/$PF" "$HANDOFF_ORIGIN" "$1" >> "$EROOT/var/tmp/handoff.trace" || die
}
pkg_preinst() { handoff_record "[${REPLACING_VERSIONS-unset}]"; }
pkg_postinst() { handoff_record "[${REPLACING_VERSIONS-unset}]"; }
pkg_config() { handoff_record config; }
pkg_prerm() { handoff_record "[${REPLACED_BY_VERSION-unset}]"; }
pkg_postrm() { handoff_record "[${REPLACED_BY_VERSION-unset}]"; }
`
