package pmscheck

// CommandStatusCase checks PMS 12.3.1 and 12.3.6. Stage the recipe as
// app-misc/state-probe-1 and compare usr/share/probe/status byte for byte.
// No package installation or access to the installed database is required.
type CommandStatusCase struct {
	EAPI   string `json:"eapi"`
	Recipe string `json:"ebuild"`
	Want   string `json:"want"`
}

// CommandStatusCases distinguishes true command status from a wrapper's
// success or a nonzero status invented by a package manager.
func CommandStatusCases() []CommandStatusCase {
	var cases []CommandStatusCase
	for _, api := range []string{"7", "8", "9"} {

		control := `probe_pipe() {
	false | true
	assert -n probe-nested
}
`
		pipeline := `	if nonfatal probe_pipe; then echo missed; else echo caught; fi
	false | true
	if nonfatal assert -n probe-failure; then echo missed; else echo caught; fi
	true | true
	if nonfatal assert -n probe-success; then echo clean; else echo rejected; fi
`
		want := "caught\ncaught\nclean\n"
		if api == "9" {
			control = ""
			pipeline = `	(exit 6) | true | (exit 19) | true
	pipestatus -v
	printf '%s\n' "$?"
	true | true
	pipestatus -v
	printf '%s\n' "$?"
`
			want = "6 0 19 0\n19\n0 0\n0\n"
		}
		cases = append(cases, CommandStatusCase{
			EAPI:   api,
			Recipe: "EAPI=" + api + "\n" + control + statusStart + pipeline + statusEnd,
			Want:   "37\nentered\n42\nvia xargs\n" + want,
		})
	}
	return cases
}

const statusStart = `DESCRIPTION="Command status probe"
HOMEPAGE="https://example.org/"
LICENSE="MIT"
SLOT=0
KEYWORDS="amd64"
S=$WORKDIR
probe_args() {
	[[ $# == 3 && $1 == "two words" && -z $2 && $3 == '*' ]] || return 11
	return 37
}
probe_status() {
	nonfatal probe_args "two words" "" '*'
	printf '%s\n' "$?"
	command nonfatal bash -c 'echo entered; exit 42'
	printf '%s\n' "$?"
	printf 'via xargs\0' | xargs -0 nonfatal printf '%s\n' || die
`

const statusEnd = `}
src_install() {
	probe_status > status || die
	insinto /usr/share/probe
	doins status
}
`
