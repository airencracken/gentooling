// Package pmscheck provides portable test inputs and expected observations.
// It does not depend on a package manager or read the host configuration.
package pmscheck

import (
	"slices"
	"strings"
)

// ProfileCase describes a parent-first stack of make.defaults assignments.
// Each layer is one NAME=value pair, without the surrounding double quotes.
// Observe Key through a final variable reference in the child.
type ProfileCase struct {
	Name    string
	Key     string
	Layers  []string
	Literal bool
	Want    string
}

// ProfileAnswer normalizes only the order of incremental tokens. Keep
// multiplicities, and preserve ordinary strings byte for byte. The prefix
// distinguishes an empty value from a missing adapter response.
func ProfileAnswer(literal bool, value string) string {
	if literal {
		return "value=" + value
	}
	tokens := strings.Fields(value)
	slices.Sort(tokens)
	return "value=" + strings.Join(tokens, " ")
}

// ProfileCases covers PMS 5.3.1 in editions 7, 8 and 9. Expectations come
// from explicit examples, independent of the evaluator under test.
func ProfileCases() []ProfileCase {
	var cases []ProfileCase
	for _, key := range []string{"USE", "USE_EXPAND", "USE_EXPAND_HIDDEN", "CONFIG_PROTECT", "CONFIG_PROTECT_MASK", "IUSE_IMPLICIT", "USE_EXPAND_IMPLICIT", "USE_EXPAND_UNPREFIXED", "ENV_UNSET"} {
		a, b, c := "ONE", "TWO", "THREE"
		switch key {
		case "USE", "IUSE_IMPLICIT":
			a, b, c = "one", "two", "three"
		case "CONFIG_PROTECT", "CONFIG_PROTECT_MASK":
			a, b, c = "/one", "/two", "/three"
		}
		add := func(name, want string, changes ...string) {
			layers := []string{key + "=-* " + a + "\t" + b}
			for _, change := range changes {
				layers = append(layers, key+"="+change)
			}
			cases = append(cases, ProfileCase{key + "/" + name, key, layers, false, want})
		}
		add("append", a+" "+b+" "+c, c)
		add("self", a+" "+b+" "+c, "${"+key+"} "+c)
		add("self-remove", b+" "+c, "$"+key+" -"+a+" "+c)
		add("empty", a+" "+b, "")
		add("remove", b+" "+c, "-"+a+"  "+c)
		add("readd", a+" "+b, "-"+a, a)
		add("reset", c, a+" -* "+c)
		add("clear", "", "-*")
		add("repeat", a+" "+b+" "+a, a)
		add("remove-all", b, a, "-"+a)
		add("early-minus", a+" "+b+" "+c, "-"+c+" "+c)
	}
	return append(cases,
		ProfileCase{"self/append", "USE", []string{"USE=one", "USE=${USE} xattr"}, false, "one xattr"},
		ProfileCase{"self/repeat", "USE", []string{"USE=a a", "USE=$USE a", "USE=${USE} b"}, false, "a a a b"},
		ProfileCase{"self/reset", "USE", []string{"USE=a b", "USE=$USE -* c", "USE=$USE d"}, false, "c d"},
		ProfileCase{"self/embedded", "IUSE_IMPLICIT", []string{"IUSE_IMPLICIT=a", "IUSE_IMPLICIT=${IUSE_IMPLICIT}b"}, false, "a ab"},
		ProfileCase{"groups/self", "CPU", []string{"USE_EXPAND=CPU", "CPU=a b", "CPU=$CPU c"}, false, "a b c"},
		ProfileCase{"ordinary/replace", "CUSTOM", []string{"CUSTOM=first second", "CUSTOM=third"}, true, "third"},
		ProfileCase{"ordinary/empty", "CUSTOM", []string{"CUSTOM=parent", "CUSTOM="}, true, ""},
		ProfileCase{"ordinary/literal", "CUSTOM", []string{"CUSTOM=first", "CUSTOM=-*  -first\tlast"}, true, "-*  -first\tlast"},
		ProfileCase{"ordinary/reference", "CUSTOM", []string{"CUSTOM=first", "CUSTOM=${CUSTOM}  last"}, true, "first  last"},
		ProfileCase{"ordinary/values", "USE_EXPAND_VALUES_CPU", []string{"USE_EXPAND=CPU", "USE_EXPAND_VALUES_CPU=a b", "USE_EXPAND_VALUES_CPU=c"}, true, "c"},
		ProfileCase{"groups/prefixed", "CPU", []string{"USE_EXPAND=CPU", "CPU=a b", "CPU=-a c"}, false, "b c"},
		ProfileCase{"groups/unprefixed", "LANGS", []string{"USE_EXPAND_UNPREFIXED=ARCH LANGS", "LANGS=de en", "LANGS=-* nl"}, false, "nl"},
		ProfileCase{"groups/late", "CPU", []string{"CPU=a b", "CPU=-a c", "USE_EXPAND=CPU"}, false, "b c"},
		ProfileCase{"groups/reclassified", "CPU", []string{"USE_EXPAND=CPU", "CPU=a b", "CPU=-b c", "USE_EXPAND=-CPU"}, true, "-b c"},
		ProfileCase{"groups/both", "CPU", []string{"USE_EXPAND=CPU", "USE_EXPAND_UNPREFIXED=ARCH CPU", "CPU=a b", "USE_EXPAND=-CPU", "CPU=-b c"}, false, "a c"},
	)
}
