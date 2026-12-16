package gentooling

import (
	"bufio"
	"io"
	"regexp"
	"strings"
)

// KnownEAPI identifies the dialects defined through PMS 9. This says
// nothing about which phases a particular package manager can execute.
func KnownEAPI(name string) bool {
	return LookupEAPI(name).Known
}

// EAPIFeatures describes PMS capabilities, independent of a caller's
// supported execution targets.
type EAPIFeatures struct {
	Known, PackageProvided                        bool
	SlotDependencies, IUSEDefaults                bool
	UseDependencies, StrongBlockers               bool
	UseDefaults, RequiredUse                      bool
	SlotOperators, StableMasks                    bool
	BDepend, ProfileDirectories, ActiveAnyOf      bool
	IDepend, ArbitraryUpdateNames                 bool
	StableDefaults, InheritProfileEAPI            bool
	NetworkTestException, PrivilegedTestException bool
	ShellOnlyVariables                            bool
}

// LookupEAPI returns no capabilities for an unknown identifier. An omitted
// EAPI in a context with a default must be resolved by the caller.
func LookupEAPI(name string) (f EAPIFeatures) {
	switch name {
	case "9":
		f.PrivilegedTestException = true
		f.ShellOnlyVariables = true
		f.StableDefaults, f.InheritProfileEAPI = true, true
		fallthrough
	case "8":
		f.NetworkTestException = true
		f.IDepend, f.ArbitraryUpdateNames = true, true
		fallthrough
	case "7":
		f.BDepend, f.ProfileDirectories, f.ActiveAnyOf = true, true, true
		fallthrough
	case "5", "6":
		f.SlotOperators, f.StableMasks = true, true
		fallthrough
	case "4":
		f.RequiredUse, f.UseDefaults = true, true
		fallthrough
	case "2", "3":
		f.UseDependencies, f.StrongBlockers = true, true
		fallthrough
	case "1":
		f.SlotDependencies, f.IUSEDefaults = true, true
		fallthrough
	case "0":
		f.Known = true
		f.PackageProvided = name != "7" && name != "8" && name != "9"
	}
	return f
}

// IgnoresDependency identifies later metadata fields that have no
// dependency semantics in this dialect. Unknown fields and EAPIs still
// need the caller's usual validation.
func (f EAPIFeatures) IgnoresDependency(class string) bool {
	return f.Known && (class == "BDEPEND" && !f.BDepend || class == "IDEPEND" && !f.IDepend)
}

var eapiAssignment = regexp.MustCompile(`^[ \t]*EAPI=(?:'([A-Za-z0-9+_.-]*)'|"([A-Za-z0-9+_.-]*)"|([A-Za-z0-9+_.-]*))[ \t]*(?:[ \t]#.*)?$`)

// headerLine consumes one physical line, without the terminating LF.
// A malformed first statement ends the search just like a valid one.
func headerLine(line string) (string, bool) {
	line = strings.TrimLeft(line, " \t")
	if line == "" || line[0] == '#' {
		return "", false
	}
	if m := eapiAssignment.FindStringSubmatch(line); m != nil {
		return m[1] + m[2] + m[3], true
	}
	return "", true
}

// EbuildHeader returns the literal identifier from PMS 7.3.1 or "" for
// an empty, malformed or absent assignment. Unknown identifiers survive.
func EbuildHeader(source string) string {
	for line := range strings.SplitSeq(source, "\n") {
		if name, done := headerLine(line); done {
			return name
		}
	}
	return ""
}

// ReadEbuildEAPI determines the effective EAPI without sourcing the ebuild.
// Empty or absent identifiers default to 0. Input errors never imply 0.
func ReadEbuildEAPI(source io.Reader) (string, error) {
	r := bufio.NewReader(source)
	for {
		line, err := r.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		name, done := headerLine(strings.TrimSuffix(line, "\n"))
		if done || err == io.EOF {
			if name == "" {
				name = "0"
			}
			return name, nil
		}
	}
}
