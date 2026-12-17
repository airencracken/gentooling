package pmscheck

import "strings"

// PhaseVariableCase describes a source ebuild at global scope (sourced
// for pkg_setup) or at phase entry. Optional names follow the export
// rules for their EAPI if defined. Unlisted names are unconstrained.
type PhaseVariableCase struct {
	EAPI         string   `json:"eapi"`
	Phase        string   `json:"phase"`
	Exported     []string `json:"exported"`
	ShellOnly    []string `json:"shell_only,omitempty"`
	Optional     []string `json:"optional,omitempty"`
	Inaccessible []string `json:"inaccessible"`
}

// PhaseVariableCases implements PMS 7/8 table 11.1, PMS 9 table 11.2
// and the replacement rules in section 11.1.2.
func PhaseVariableCases(api string) []PhaseVariableCase {
	if api != "7" && api != "8" && api != "9" {
		return nil
	}
	var cases []PhaseVariableCase
	for _, phase := range []string{
		"global", "pkg_pretend", "pkg_setup", "pkg_nofetch",
		"src_unpack", "src_prepare", "src_configure", "src_compile", "src_test", "src_install",
		"pkg_preinst", "pkg_postinst", "pkg_prerm", "pkg_postrm", "pkg_config", "pkg_info",
	} {
		tc := PhaseVariableCase{EAPI: api, Phase: phase, Inaccessible: []string{"DESTTREE", "INSDESTTREE"}}
		for _, name := range requiredVariables(api, phase) {
			if api == "9" && !alwaysExported(name) {
				tc.ShellOnly = append(tc.ShellOnly, name)
			} else {
				tc.Exported = append(tc.Exported, name)
			}
		}
		if phase == "pkg_setup" || phase == "pkg_pretend" {
			tc.Optional = []string{"REPLACING_VERSIONS"}
		}
		cases = append(cases, tc)
	}
	return cases
}

func alwaysExported(name string) bool {
	switch name {
	case "HOME", "TMPDIR", "BROOT", "SYSROOT", "ESYSROOT":
		return true
	}
	return false
}

func requiredVariables(api, phase string) []string {
	names := strings.Fields("P PF PN CATEGORY PV PR PVR T TMPDIR HOME EPREFIX USE")
	src := strings.HasPrefix(phase, "src_")
	install := phase == "pkg_preinst" || phase == "pkg_postinst"
	remove := phase == "pkg_prerm" || phase == "pkg_postrm"
	if phase != "global" || api != "9" {
		names = append(names, "EBUILD_PHASE", "EBUILD_PHASE_FUNC")
	}
	if src || phase == "pkg_nofetch" {
		names = append(names, "A")
	}
	if src || phase == "global" {
		names = append(names, "FILESDIR", "DISTDIR", "WORKDIR")
	}
	if src {
		names = append(names, "S")
	} else if phase != "global" {
		names = append(names, "ROOT", "EROOT", "MERGE_TYPE")
	}
	if src || (phase == "pkg_setup" && api != "7") {
		names = append(names, "SYSROOT", "ESYSROOT", "BROOT")
	} else if api == "9" && (install || remove) {
		names = append(names, "BROOT")
	}
	if phase == "src_install" || phase == "pkg_preinst" ||
		(api == "9" && src) || (api != "9" && phase == "pkg_postinst") {
		names = append(names, "D", "ED")
	}
	if install {
		names = append(names, "REPLACING_VERSIONS")
	}
	if remove {
		names = append(names, "REPLACED_BY_VERSION")
	}
	return names
}
