package pmscheck

// UseDependencyCase describes cat/client depending on cat/pkg-1. The caller
// declares x. The provider can declare x enabled, disabled or omit it entirely.
type UseDependencyCase struct {
	EAPI     string `json:"eapi"`
	Atom     string `json:"atom"`
	Caller   bool   `json:"caller"`
	Provider string `json:"provider"`
	Want     bool   `json:"want"`
}

// UseDependencyCases covers the six forms in PMS 8.3.4 (8.2.6.4 in PMS 7).
// Truth tables are indexed by caller off/on, then provider absent/off/on.
// A conditional with a false guard imposes no requirement on the provider.
func UseDependencyCases(api string) []UseDependencyCase {
	if api != "7" && api != "8" && api != "9" {
		return nil
	}
	var cases []UseDependencyCase
	for _, row := range []struct{ expr, want string }{
		{"x", "001001"}, {"-x", "010010"}, {"x=", "010001"}, {"!x=", "001010"}, {"x?", "111001"}, {"!x?", "010111"},
		{"x(+)", "101101"}, {"-x(+)", "010010"}, {"x(+)=", "010101"}, {"!x(+)=", "101010"}, {"x(+)?", "111101"}, {"!x(+)?", "010111"},
		{"x(-)", "001001"}, {"-x(-)", "110110"}, {"x(-)=", "110001"}, {"!x(-)=", "001110"}, {"x(-)?", "111001"}, {"!x(-)?", "110111"},
		{"x,-x", "000000"}, {"x?,!x?", "010001"}, {"x,x", "001001"},
	} {
		for i, expected := range row.want {
			cases = append(cases, UseDependencyCase{api, "cat/pkg[" + row.expr + "]", i >= 3, [3]string{"absent", "off", "on"}[i%3], expected == '1'})
		}
	}
	return cases
}
