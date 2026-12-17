package pmscheck

// SavedProfileCase probes PMS 9.1 and 11.1–2. Build app-misc/probe-1 in
// an isolated root. Replace the build defaults with CurrentDefaults before
// removal, or before installing a binary in a different root. Compare the
// lines in EROOT/profile-trace with Trace. The build image also contains
// the initial observation in usr/share/probe/profile.
type SavedProfileCase struct {
	EAPI            string `json:"eapi"`
	BuildDefaults   string `json:"build_defaults"`
	CurrentDefaults string `json:"current_defaults"`
	Recipe          string `json:"ebuild"`
	Initial         string `json:"initial"`
	Trace           string `json:"trace"`
}

func SavedProfileCases() []SavedProfileCase {
	var cases []SavedProfileCase
	for _, api := range []string{"7", "8", "9"} {
		visibility := "exported"
		if api == "9" {
			visibility = "shell"
		}
		want := "build " + visibility + " original"
		cases = append(cases, SavedProfileCase{
			EAPI:            api,
			BuildDefaults:   "USE_EXPAND=\"PROFILE_PROBE\"\nPROBE_ORDINARY=\"original\"\n",
			CurrentDefaults: "USE_EXPAND=\"CURRENT_PROBE\"\nPROBE_ORDINARY=\"changed\"\n",
			Recipe:          "EAPI=" + api + "\n" + savedProfileRecipe,
			Initial:         "install " + want + "\n",
			Trace:           "preinst " + want + "\npostinst " + want + "\nprerm " + want + "\npostrm " + want + "\n",
		})
	}
	return cases
}

const savedProfileRecipe = `DESCRIPTION="Saved profile environment probe"
HOMEPAGE="https://example.org/"
LICENSE="MIT"
SLOT=0
KEYWORDS="amd64"
S=$WORKDIR
probe_profile() {
	local origin=missing visibility=shell
	case " $USE_EXPAND " in
		*" CURRENT_PROBE "*) origin=current ;;
		*" PROFILE_PROBE "*) origin=build ;;
	esac
	if printenv USE_EXPAND >/dev/null; then visibility=exported; fi
	printf '%s %s %s %s\n' "$EBUILD_PHASE" "$origin" "$visibility" "${PROBE_ORDINARY-unset}" || die
}
src_install() {
	probe_profile > profile || die
	insinto /usr/share/probe
	doins profile
}
pkg_preinst() { probe_profile >> "$EROOT/profile-trace" || die; }
pkg_postinst() { probe_profile >> "$EROOT/profile-trace" || die; }
pkg_prerm() {
	probe_profile >> "$EROOT/profile-trace" || die
	export PROBE_REMOVAL="from-prerm"
}
pkg_postrm() {
	[[ $(printenv PROBE_REMOVAL) == from-prerm ]] || die "lost removal export"
	probe_profile >> "$EROOT/profile-trace" || die
}
`
