package pmscheck

// MetadataCase is a self-contained global-scope probe for cat/probe-1.
// Eclasses maps names (without suffixes) to file contents. Compare INHERITED,
// IUSE and DEFINED_PHASES as unordered tokens. Unset RDEPEND reads as empty.
type MetadataCase struct {
	Name     string            `json:"name"`
	EAPI     string            `json:"eapi"`
	Ebuild   string            `json:"ebuild"`
	Eclasses map[string]string `json:"eclasses"`
	Want     map[string]string `json:"want"`
}

// MetadataCases exercises PMS chapter 7 without a profile or installed tree.
func MetadataCases(api string) []MetadataCase {
	if api != "7" && api != "8" && api != "9" {
		return nil
	}
	header := "EAPI=" + api + "\n"
	const base = `DESCRIPTION="metadata probe"
SLOT=3/7
HOMEPAGE="https://one.invalid/ https://two.invalid/"
KEYWORDS="amd64 ~arm64"
IUSE="+base"
DEPEND="cat/build"
`
	const exported = `outer_src_compile() { die "unexpected compile"; }
EXPORT_FUNCTIONS src_compile
`
	var cases []MetadataCase
	for _, tc := range []struct{ name, outer, body, runtime, phases string }{
		{"unset", "", "", "", "-"},
		{"empty", exported, "RDEPEND=\n", "", "compile"},
		{"explicit", exported, "RDEPEND=cat/runtime\npkg_setup() { die 'unexpected setup'; }\n", "cat/runtime", "compile setup"},
	} {
		cases = append(cases, MetadataCase{
			Name: tc.name, EAPI: api,
			Ebuild:   header + "inherit outer\nIUSE=app\n" + tc.body,
			Eclasses: map[string]string{"outer": "inherit inner\nIUSE=-outer\n" + tc.outer, "inner": base},
			Want: map[string]string{
				"EAPI": api, "DESCRIPTION": "metadata probe", "SLOT": "3/7",
				"HOMEPAGE": "https://one.invalid/ https://two.invalid/", "KEYWORDS": "amd64 ~arm64",
				"IUSE": "+base -outer app", "DEPEND": "cat/build", "RDEPEND": tc.runtime,
				"INHERITED": "inner outer", "DEFINED_PHASES": tc.phases,
			},
		})
	}
	return cases
}
