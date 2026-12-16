package gentooling

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/airencracken/gentooling/pmscheck"
)

func TestEbuildHeader(t *testing.T) {
	for _, api := range []string{"7", "8", "9"} {
		for _, tc := range pmscheck.HeaderCases(api) {
			t.Run(api+"/"+tc.Name, func(t *testing.T) {
				got := EbuildHeader(tc.Source)
				if got == "" {
					got = "0"
				}
				stream, err := ReadEbuildEAPI(iotest.OneByteReader(strings.NewReader(tc.Source)))
				if err != nil || got != tc.Want || stream != tc.Want {
					t.Fatalf("string %q stream %q (%v), want %q", got, stream, err, tc.Want)
				}
			})
		}
	}
	long := "#" + strings.Repeat("x", 100000) + "\nEAPI=9\n"
	r := io.MultiReader(strings.NewReader(long), iotest.ErrReader(io.ErrUnexpectedEOF))
	if got, err := ReadEbuildEAPI(r); got != "9" || err != nil {
		t.Fatal(got, err)
	}
	r = io.MultiReader(strings.NewReader("EAPI=9"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if got, err := ReadEbuildEAPI(r); got != "" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(got, err)
	}
}

func TestKnownEAPI(t *testing.T) {
	for _, name := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"} {
		if !KnownEAPI(name) {
			t.Error(name)
		}
	}
	for _, name := range []string{"", "00", "07", " 8", "8\n", "9 ", "9.0", "+9", "10", "9999999999999999999", "future"} {
		if LookupEAPI(name) != (EAPIFeatures{}) {
			t.Errorf("unknown EAPI %q supplied features", name)
		}
	}
}

func TestInstalledOpaqueEAPI(t *testing.T) {
	for _, level := range []string{"7", "8", "9", "09", " 9", "9 ", "9.0", "9\n", " "} {
		root := t.TempDir()
		dir := writeInstalled(t, root, "cat/pkg-1", nil)
		if err := os.WriteFile(filepath.Join(dir, "EAPI"), []byte(level+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		var observed string
		result, err := ReadInstalled(t.Context(), SystemPaths{VDB: root}, InstalledOptions{Integrity: AllowPartial, AcceptEAPI: func(value string) bool {
			observed = value
			return KnownEAPI(value)
		}})
		if err != nil || observed != level || (len(result.Packages) == 1) != KnownEAPI(level) || (len(result.Issues) > 0) == KnownEAPI(level) {
			t.Errorf("record %q observed %q, packages %d issues %v error %v", level, observed, len(result.Packages), result.Issues, err)
		}
	}
}
