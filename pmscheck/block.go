package pmscheck

// BlockCase asks for cat/app-1:0 with cat/lib-1:0 installed. Each additional
// recipe is a version and slot of cat/lib. All recipes use the case EAPI.
// Expect describes a safe plan under the documented update policy. PMS
// requires absence of an active blocked match in the final state and forbids
// deferring strong blocks. It does not prescribe a solver preference.
type BlockCase struct {
	EAPI       string   `json:"eapi"`
	Name       string   `json:"name"`
	Field      string   `json:"field"`
	Expression string   `json:"expression"`
	Recipes    []string `json:"library_versions,omitempty"`
	Expect     string   `json:"expect"`
	Before     string   `json:"absent_before,omitempty"`
}

// BlockCases exercises PMS 7 §8.2.6.2 and PMS 8/9 §8.3.2. An empty Before
// permits overlap, but never permits a blocked match in the final graph.
func BlockCases(api string) []BlockCase {
	if api != "7" && api != "8" && api != "9" {
		return nil
	}
	var cases []BlockCase
	add := func(name, field, expr, want, before string, versions ...string) {
		cases = append(cases, BlockCase{api, name, field, expr, versions, want, before})
	}
	add("weak-self", "RDEPEND", "!cat/app", "keep", "")
	add("strong-self", "RDEPEND", "!!cat/app", "reject", "")
	add("other-slot", "RDEPEND", "!!cat/lib:1", "keep", "")
	add("weak-upgrade", "RDEPEND", "!<cat/lib-2", "upgrade", "", "2:0", "3:1")
	add("strong-upgrade", "RDEPEND", "!!<cat/lib-2", "upgrade", "preinst", "2:0", "3:1")
	add("no-successor", "RDEPEND", "!!<cat/lib-2", "remove", "preinst", "3:1")
	add("choice", "RDEPEND", "|| ( !!<cat/lib-2 cat/missing )", "upgrade", "preinst", "2:0", "3:1")
	add("nested-choice", "BDEPEND", "|| ( cat/missing || ( !!<cat/lib-2 cat/absent ) )", "upgrade", "setup", "2:0")
	add("satisfied", "RDEPEND", "|| ( !!<cat/lib-2 =cat/lib-1 )", "keep", "", "2:0")
	add("weak-build", "DEPEND", "!cat/lib", "remove", "")
	add("strong-build", "DEPEND", "!!cat/lib", "remove", "setup")
	add("strong-host", "BDEPEND", "!!cat/lib", "remove", "setup")
	add("weak-runtime", "RDEPEND", "!cat/lib", "remove", "")
	add("strong-runtime", "RDEPEND", "!!cat/lib", "remove", "preinst")
	if api != "7" {
		add("strong-install", "IDEPEND", "!!cat/lib", "remove", "preinst")
	}
	return cases
}
