package gentooling

import (
	"errors"
	"testing"
)

func TestParsePackageID(t *testing.T) {
	got, err := ParsePackageID("dev-libs/libfoo-bar-1.2.3-r1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Category != "dev-libs" || got.Name != "libfoo-bar" || got.Version != "1.2.3-r1" {
		t.Fatalf("unexpected identity: %+v", got)
	}
	if got.CP() != "dev-libs/libfoo-bar" || got.CPV() != "dev-libs/libfoo-bar-1.2.3-r1" {
		t.Fatalf("unexpected rendering: CP=%q CPV=%q", got.CP(), got.CPV())
	}
}

func TestParsePackageIDRejectsAdversarialInputs(t *testing.T) {
	for _, value := range []string{"", "dev-libs", "/foo-1", "./foo-1", "../foo-1", "dev-libs/-1", "dev-libs/foo", "dev-libs/foo-x", "dev-libs/foo-1/other"} {
		t.Run(value, func(t *testing.T) {
			if _, err := ParsePackageID(value); !errors.Is(err, ErrInvalidData) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func FuzzParsePackageIDNeverPanics(f *testing.F) {
	for _, value := range []string{"dev-libs/libfoo-1", "sys-kernel/gentoo-sources-6.18.1-r2", "", "////", "a/b-1_rc1"} {
		f.Add(value)
	}
	f.Fuzz(func(t *testing.T, value string) {
		id, err := ParsePackageID(value)
		if err == nil && id.CPV() != value {
			t.Fatalf("round trip changed %q to %q", value, id.CPV())
		}
	})
}

func TestSplitCPV(t *testing.T) {
	for _, tc := range []struct{ value, name, version string }{
		{"x11-libs/gtk+", "gtk+", ""},
		{"x11-libs/gtk+-2.24.33-r4", "gtk+", "2.24.33-r4"},
		{"x11-libs/font-100dpi-1.2_rc1", "font-100dpi", "1.2_rc1"},
		{"x11-libs/foo-1-r999999999999999999999", "foo", "1-r999999999999999999999"},
	} {
		cat, name, version, err := SplitCPV(tc.value)
		if err != nil || cat != "x11-libs" || name != tc.name || version != tc.version {
			t.Fatalf("%q: %q %q %q %v", tc.value, cat, name, version, err)
		}
	}
	for _, raw := range []string{"", "pkg", "cat/", "cat/pkg-1-2", "=cat/pkg-1", "cat/pkg:0", "cat/pkg::repo", "cat/pkg[foo]", "a/b/c"} {
		cat, name, version, err := SplitCPV(raw)
		if !errors.Is(err, ErrInvalidData) || cat != "" || name != "" || version != "" {
			t.Errorf("%q: %q %q %q %v", raw, cat, name, version, err)
		}
	}
}
