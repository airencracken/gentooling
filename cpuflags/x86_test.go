package cpuflags_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/airencracken/gentooling/cpuflags"
)

const descriptions = `# cpuinfo aliases
mmxext - Extended MMX [mmxext] or [sse]
sha - SHA instructions
avx2 - AVX2
sse3 - SSE3 [pni]
ssse3 - Supplemental SSE3
`

func TestCommonAfterMapping(t *testing.T) {
	input := "processor : 0\nflags : mmxext sha_ni avx2 avx2 pni unrelated\n\nprocessor : 3\nflags : sse sha_ni pni\n"
	r, err := cpuflags.X86(strings.NewReader(input), strings.NewReader(descriptions))
	if err != nil || r.Processors != 2 || !slices.Equal(r.Common, []string{"mmxext", "sha", "sse3"}) || !slices.Equal(r.Different, []string{"avx2"}) {
		t.Fatal(r, err)
	}
}

func TestFailClosed(t *testing.T) {
	const good = "processor : 0\nflags : mmxext\n"
	for _, input := range []string{"", "flags : mmxext", good + "processor : 1", good + "flags : avx2", good + good, "processor : 0\nFeatures : neon", "processor: 0\nflags: " + strings.Repeat("a", 65537)} {
		if r, err := cpuflags.X86(strings.NewReader(input), strings.NewReader(descriptions)); err == nil || len(r.Common) != 0 {
			t.Fatal(r, err)
		}
	}
	for _, desc := range []string{"# empty", descriptions + descriptions, "bad-flag - [mmxext]"} {
		if _, err := cpuflags.X86(strings.NewReader(good), strings.NewReader(desc)); err == nil {
			t.Fatal(desc)
		}
	}
}
