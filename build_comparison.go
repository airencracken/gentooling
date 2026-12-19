package gentooling

import (
	"slices"
	"strings"
)

// BuildProfile describes observed or requested build settings. USE contains
// enabled flags and may also include explicit -flag entries. Callers choose
// which settings to compare. A missing or empty value means unknown.
type BuildProfile struct {
	USE      []string
	Settings map[string]string
}

// BuildComparison describes observed differences, not installability.
// Compiler and linker options are opaque ordered text, never shell input.
type BuildComparison struct {
	USEChanges []string
	Settings   []BuildDifference
}

// BuildDifference records one setting present in either profile.
type BuildDifference struct {
	Name, Local, Candidate string
	Status                 BuildMatch
}

type BuildMatch string

const (
	BuildUnknown BuildMatch = "unknown"
	BuildEqual   BuildMatch = "equal"
	BuildChanged BuildMatch = "changed"
)

// CompareBuilds compares two profiles without modifying them. A +flag is
// enabled only in candidate. A -flag is enabled only in local. Settings and
// flag changes are sorted for stable reports across machines.
func CompareBuilds(local, candidate BuildProfile) BuildComparison {
	a, b := enabledBuildFlags(local.USE), enabledBuildFlags(candidate.USE)
	var diff BuildComparison
	for f := range a {
		if !b[f] {
			diff.USEChanges = append(diff.USEChanges, "-"+f)
		}
	}
	for f := range b {
		if !a[f] {
			diff.USEChanges = append(diff.USEChanges, "+"+f)
		}
	}
	slices.Sort(diff.USEChanges)
	names := make([]string, 0, len(local.Settings)+len(candidate.Settings))
	for k := range local.Settings {
		names = append(names, k)
	}
	for k := range candidate.Settings {
		if _, ok := local.Settings[k]; !ok {
			names = append(names, k)
		}
	}
	slices.Sort(names)
	for _, k := range names {
		x, y := strings.TrimSpace(local.Settings[k]), strings.TrimSpace(candidate.Settings[k])
		status := BuildChanged
		switch {
		case x == "" || y == "":
			status = BuildUnknown
		case x == y:
			status = BuildEqual
		}
		diff.Settings = append(diff.Settings, BuildDifference{k, x, y, status})
	}
	return diff
}

func enabledBuildFlags(flags []string) map[string]bool {
	result := map[string]bool{}
	for _, flag := range flags {
		name := strings.TrimLeft(flag, "+-")
		if name == "" {
			continue
		}
		if strings.HasPrefix(flag, "-") {
			delete(result, name)
		} else {
			result[name] = true
		}
	}
	return result
}
