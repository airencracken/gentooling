package pmscheck

// RemovalToolCase exercises PMS §8.1 on a disposable native root. Install
// Tool then Consumer. Optionally unmerge Tool before unmerging Consumer.
// Compare Trace relative to EROOT. Each unmerge is a separate transaction.
type RemovalToolCase struct {
	EAPI       string `json:"eapi"`
	Name       string `json:"name"`
	Tool       string `json:"app-misc/pms-tool/pms-tool-1.ebuild"`
	Consumer   string `json:"app-misc/pms-client/pms-client-1.ebuild"`
	RemoveTool bool   `json:"remove_tool"`
	Trace      string `json:"var/tmp/pms-removal-trace"`
}

// RemovalToolCases covers both editions with IDEPEND. The removal hooks
// work with or without the tool, but the install hooks require it.
func RemovalToolCases() []RemovalToolCase {
	var cases []RemovalToolCase
	for _, api := range []string{"8", "9"} {
		base := "EAPI=" + api + "\n" + `SLOT=0
KEYWORDS="amd64"
DESCRIPTION="Standalone removal probe"
LICENSE="MIT"
S=${WORKDIR}
`
		tool := base + `src_install() {
	printf '%s\n' '#!/bin/sh' 'echo "tool-$1"' > pms-install-tool || die
	exeinto /opt/pms-tool
	doexe pms-install-tool
}
`
		client := base + `IDEPEND="app-misc/pms-tool"
src_install() {
	echo payload > payload || die
	insinto /opt/pms-client
	doins payload
}
probe_tool() {
	local state=absent tool="${BROOT}/opt/pms-tool/pms-install-tool"
	if has_version -b app-misc/pms-tool; then
		[[ $( "$tool" "$EBUILD_PHASE" ) == "tool-$EBUILD_PHASE" ]] || die "installer failed"
		state=present
	elif [[ $1 == required || -e $tool ]]; then
		die "missing installer or inconsistent host database"
	fi
	echo "$EBUILD_PHASE $state" >> "${EROOT}/var/tmp/pms-removal-trace" || die
}
pkg_preinst() { probe_tool required; }
pkg_postinst() { probe_tool required; }
pkg_prerm() {
	[[ -f ${EROOT}/opt/pms-client/payload ]] || die "missing payload"
	probe_tool optional
}
pkg_postrm() {
	[[ ! -e ${EROOT}/opt/pms-client/payload ]] || die "stale payload"
	probe_tool optional
}
`
		const install = "preinst present\npostinst present\n"
		for _, state := range []string{"absent", "present"} {
			cases = append(cases, RemovalToolCase{
				EAPI: api, Name: state, Tool: tool, Consumer: client, RemoveTool: state == "absent",
				Trace: install + "prerm " + state + "\npostrm " + state + "\n",
			})
		}
	}
	return cases
}
