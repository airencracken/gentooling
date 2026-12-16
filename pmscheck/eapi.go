package pmscheck

// HeaderCase describes one physical ebuild prefix, before Bash expansion.
type HeaderCase struct{ Name, Source, Want string }

// HeaderCases covers both eligible and ineligible assignments. Want is
// the effective EAPI, including the default for an absent assignment.
func HeaderCases(api string) []HeaderCase {
	return []HeaderCase{
		{"bare", "EAPI=" + api, api},
		{"single", " \t# ignored\n \n\tEAPI='" + api + "' # comment\n", api},
		{"double", "EAPI=\"" + api + "\"\t#\n", api},
		{"first", "EAPI=" + api + "\nEAPI=54\n", api},
		{"empty", "EAPI=\nEAPI=" + api, "0"},
		{"quoted-empty", "EAPI=\"\"", "0"},
		{"absent", "# EAPI=" + api + "\n\t", "0"},
		{"late", "DESCRIPTION=x\nEAPI=" + api, "0"},
		{"unbalanced", "EAPI='" + api + "\"", "0"},
		{"continuation", "EAPI=\\\n" + api, "0"},
		{"suffix", "EAPI=" + api + "#comment", "0"},
		{"semicolon", "EAPI=" + api + "; :", "0"},
		{"extra", "EAPI=" + api + " SLOT=0", "0"},
		{"crlf", "EAPI=" + api + "\r\n", "0"},
		{"whitespace", "\v\nEAPI=" + api, "0"},
		{"expansion", "EAPI=$X", "0"},
		{"nonascii", "EAPI=" + api + "é", "0"},
		{"zero", "EAPI=0", "0"},
		{"leading-zero", "EAPI=0" + api, "0" + api},
		{"leading-plus", "EAPI=+" + api, "+" + api},
		{"future", "EAPI=10", "10"},
		{"fraction", "EAPI=" + api + ".0", api + ".0"},
		{"opaque", "EAPI=" + api + "+Ab.c_d-1", api + "+Ab.c_d-1"},
		{"huge", "EAPI=9999999999999999999999999", "9999999999999999999999999"},
	}
}
