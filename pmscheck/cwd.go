package pmscheck

// WorkingDirectoryCase isolates entry to one phase of app-misc/state-probe-1.
// Seed WORKDIR and any existing S with Makefile before invoking Phase. Expect
// exactly one PMS_CWD line containing the absolute directory, or an explicit
// directory error before the phase body for "reject".
type WorkingDirectoryCase struct {
	EAPI     string            `json:"eapi"`
	Name     string            `json:"name"`
	Phase    string            `json:"phase"`
	Source   string            `json:"source"`
	Archive  string            `json:"archive"`
	Ebuild   string            `json:"ebuild"`
	Eclasses map[string]string `json:"eclasses,omitempty"`
	Makefile string            `json:"makefile"`
	Want     string            `json:"want"`
}

// WorkingDirectoryCases covers PMS `9.1.1 and 9.1.8, including the
// retroactive correction in gentoo/pms 0038f90 for EAPI 4 and later.
func WorkingDirectoryCases(api string) []WorkingDirectoryCase {
	switch api {
	case "7", "8", "9":
	default:
		return nil
	}
	const header = `
DESCRIPTION="Phase directory probe"
HOMEPAGE="https://example.org/"
SLOT="0"
KEYWORDS="amd64"
LICENSE="MIT"
`
	const makefile = `.PHONY: check test install
check test install:
	@printf 'PMS_CWD %s\n' "$$PWD"
`
	const custom = `src_test() { printf 'PMS_CWD %s\n' "$PWD"; }`
	var cases []WorkingDirectoryCase
	add := func(name, source, body, want string) *WorkingDirectoryCase {
		cases = append(cases, WorkingDirectoryCase{EAPI: api, Name: name, Phase: "src_test", Source: source,
			Ebuild: "EAPI=" + api + header + body + "\n", Makefile: makefile, Want: want})
		return &cases[len(cases)-1]
	}
	add("default", "missing", "", "WORKDIR")
	add("file", "file", "", "WORKDIR")
	add("present", "directory", "", "S")
	add("present-custom", "directory", custom, "S")
	add("archive", "missing", `SRC_URI="https://example.invalid/probe.tar"`, "reject").Archive = "probe.tar"
	add("custom", "missing", custom, "reject")
	add("inherited", "missing", "inherit cwdprobe", "reject").Eclasses = map[string]string{
		"cwdprobe": "cwdprobe_" + custom + "\nEXPORT_FUNCTIONS src_test\n",
	}
	for _, phase := range []string{"unpack", "prepare", "configure", "compile"} {
		add(phase, "missing", "src_"+phase+"() { :; }", "reject")
	}
	add("later", "missing", "src_install() { :; }", "WORKDIR")
	add("after-test", "missing", custom, "reject").Phase = "src_install"
	return cases
}
