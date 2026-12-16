package pmscheck

// RetryCase describes one replacement in a fresh disposable root. Install
// version 1 first. Enable tests and allow the probe to append to the trace
// during source phases. Interrupt the update immediately after StopAfter.
// A separate build attempt gets its own trace segment.
type RetryCase struct {
	EAPI      string   `json:"eapi"`
	Previous  string   `json:"app-misc/pms-retry/pms-retry-1.ebuild"`
	Incoming  string   `json:"app-misc/pms-retry/pms-retry-2.ebuild"`
	StopAfter string   `json:"stop_after"`
	TracePath string   `json:"trace_path"`
	Phases    []string `json:"phases"`
}

// RetryCases covers PMS §11.3 and the ordinary upgrade sequence in §9.2.
// Phase counts apply per build attempt. Recovery policy belongs to the
// implementation, including the decision to require operator review.
func RetryCases() []RetryCase {
	var cases []RetryCase
	for _, api := range []string{"7", "8", "9"} {
		const trace = "var/tmp/pms-retry-trace"
		base := "EAPI=" + api + "\n" + `SLOT=0
KEYWORDS="amd64"
DESCRIPTION="Phase invocation probe"
LICENSE="MIT"
S=${WORKDIR}
record_phase() {
	echo "$EBUILD_PHASE_FUNC" >> "${EROOT}/` + trace + `" || die "trace failed"
}
install_version() {
	echo "$PV" > "$T/version" || die
	insinto /usr/share/pms-retry
	doins "$T/version"
}
`
		old := base + `src_install() { install_version; }
pkg_prerm() { record_phase; }
pkg_postrm() { record_phase; }
`
		next := base + `pkg_pretend() { record_phase; }
pkg_setup() { record_phase; }
src_unpack() { record_phase; }
src_prepare() { record_phase; default; }
src_configure() { record_phase; }
src_compile() { record_phase; }
src_test() { record_phase; }
src_install() { record_phase; install_version; }
pkg_preinst() { record_phase; }
pkg_postinst() { record_phase; }
`
		phases := []string{"pkg_pretend", "pkg_setup", "src_unpack", "src_prepare", "src_configure", "src_compile", "src_test", "src_install", "pkg_preinst", "pkg_prerm", "pkg_postrm", "pkg_postinst"}
		for _, phase := range phases {
			cases = append(cases, RetryCase{api, old, next, phase, trace, append([]string(nil), phases...)})
		}
	}
	return cases
}
