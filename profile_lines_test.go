package gentooling

import (
	"reflect"
	"slices"
	"testing"
)

func TestProfileLineRemoval(t *testing.T) {
	// Compare the layered implementation with literal forward deletion.
	choices := []string{"cat/pkg a", "cat/pkg  a", "cat/pkg -a", "-cat/pkg a", "-cat/pkg -a"}
	for n := range 3125 {
		input := make([]string, 5)
		var want []string
		id := n
		for i := range input {
			v := choices[id%len(choices)]
			id /= len(choices)
			input[i] = v
			if v[0] == '-' {
				want = slices.DeleteFunc(want, func(line string) bool { return line == v[1:] })
			} else {
				want = append(want, v)
			}
		}
		original := slices.Clone(input)
		got := StackProfileLines([][]string{input[:2], nil, input[2:]}, func(s string) string { return s })
		if len(got) != 3 || !slices.Equal(slices.Concat(got...), want) || !slices.Equal(input, original) {
			t.Fatalf("input %q became %q, got %q want %q", original, input, got, want)
		}
	}
	parent := []string{"cat/pkg a", "cat/pkg b"}
	layers := [][]string{parent, {"-cat/pkg a"}, parent}
	got := StackProfileLines(layers, func(s string) string { return s })
	if !reflect.DeepEqual(got, [][]string{{"cat/pkg b"}, {}, {"cat/pkg a", "cat/pkg b"}}) {
		t.Fatalf("repeated parent: %v", got)
	}
}

func TestProfileRemovalSources(t *testing.T) {
	paths, base, leaf := profileFixture(t)
	writeProfileFile(t, base, "package.use", "cat/pkg x\ncat/pkg  x\ncat/pkg x\n")
	writeProfileFile(t, leaf, "package.use", "-cat/pkg x\ncat/pkg y\n")
	report, err := InspectProfile(t.Context(), paths, "active")
	if err != nil {
		t.Fatal(err)
	}
	p, ok := report.ExplainPolicy("package.use")
	if !ok || !slices.Equal(p.Values, []string{"cat/pkg  x", "cat/pkg y"}) || len(p.Contributions) != 5 {
		t.Fatalf("inspection: %+v", p)
	}
	rules := report.Config.Profile.PackageUse
	if len(rules) != 2 || rules[0].Source.Line != 2 || rules[1].Source.Line != 2 || rules[0].Source.Path == rules[1].Source.Path {
		t.Fatalf("sources: %+v", rules)
	}
}
