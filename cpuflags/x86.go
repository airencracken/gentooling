// Package cpuflags compares recorded Linux CPU capabilities with Gentoo's
// USE_EXPAND descriptions. Callers choose the machine and repository inputs.
package cpuflags

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

// X86Report describes online processors in one cpuinfo snapshot. Only Common
// is a candidate for CPU_FLAGS_X86. Different lists flags missing on some CPUs.
type X86Report struct {
	Processors int      `json:"processors"`
	Common     []string `json:"common"`
	Different  []string `json:"different"`
}

var flagName = regexp.MustCompile(`^[a-z0-9_]+$`)
var alias = regexp.MustCompile(`\[([a-z0-9_]+)\]`)

// X86 reads Linux /proc/cpuinfo and profiles/desc/cpu_flags_x86.desc.
// The kernel may mask features. This reflects what it advertised, without
// executing CPUID or assuming all processors have identical capabilities.
func X86(cpuinfo, descriptions io.Reader) (X86Report, error) {
	rules := make(map[string][]string)
	sc := bufio.NewScanner(descriptions)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, desc, ok := strings.Cut(line, " - ")
		if !ok || !flagName.MatchString(name) || rules[name] != nil || desc == "" {
			return X86Report{}, fmt.Errorf("invalid or duplicate CPU_FLAGS_X86 description for %q", name)
		}
		rules[name] = []string{name}
		// The Gentoo descriptions list Linux spellings in square
		// brackets, except that sha_ni appears as plain sha.
		if name == "sha" {
			rules[name] = append(rules[name], "sha_ni")
		}
		for _, match := range alias.FindAllStringSubmatch(desc, -1) {
			rules[name] = append(rules[name], match[1])
		}
	}
	if err := sc.Err(); err != nil {
		return X86Report{}, err
	}
	if len(rules) == 0 {
		return X86Report{}, fmt.Errorf("no CPU_FLAGS_X86 descriptions")
	}

	var report = X86Report{Common: []string{}, Different: []string{}}
	counts := map[string]int{}
	seen := map[string]bool{}
	var processor string
	sc = bufio.NewScanner(cpuinfo)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "processor":
			if processor != "" || seen[v] || v == "" {
				return X86Report{}, fmt.Errorf("missing flags or invalid processor record %q", v)
			}
			processor = v
			seen[v] = true
		case "flags":
			if processor == "" || v == "" {
				return X86Report{}, fmt.Errorf("empty or unexpected x86 flags record")
			}
			features := map[string]bool{}
			for _, word := range strings.Fields(v) {
				features[word] = true
			}
			for flag, spellings := range rules {
				for _, spelling := range spellings {
					if features[spelling] {
						counts[flag]++
						break
					}
				}
			}
			report.Processors++
			processor = ""
		}
	}
	if err := sc.Err(); err != nil {
		return X86Report{}, err
	}
	if processor != "" || report.Processors == 0 {
		return X86Report{}, fmt.Errorf("missing processor or x86 flags in cpuinfo")
	}
	for flag, count := range counts {
		if count == report.Processors {
			report.Common = append(report.Common, flag)
		} else {
			report.Different = append(report.Different, flag)
		}
	}
	slices.Sort(report.Common)
	slices.Sort(report.Different)
	return report, nil
}
