package gentooling

import (
	"errors"
	"strings"
	"testing"
)

func TestPackageIdentityAgreement(t *testing.T) {
	for _, cpv := range []string{"cat/a--1", "_a+./_foo+-1.0-r0", "cat/font-100dpi-1", "cat/" + strings.Repeat("x-1-", 4096) + "tail-1"} {
		id, err := ParsePackageID(cpv)
		a, ae := Parse(cpv)
		if err != nil || ae != nil || a.Version == nil || a.Package != id.Name || a.Version.Raw != id.Version || id.CPV() != cpv || a.String() != cpv {
			t.Errorf("disagree on %.50q: %.100v %.100v", cpv, err, ae)
		}
	}
	for _, cpv := range []string{"+cat/x-1", ".cat/x-1", "-cat/x-1", "cat/+foo-1", "cat/f.oo-1", "cat/a-1-2", "cat/pkg-1_rc-r4-3"} {
		if _, err := ParsePackageID(cpv); !errors.Is(err, ErrInvalidData) {
			t.Errorf("accepted identity %q", cpv)
		}
		if _, err := Parse(cpv); !errors.Is(err, ErrInvalidData) {
			t.Errorf("accepted CPV %q", cpv)
		}
	}
	for _, raw := range []string{"cat/x::repo-1", "cat/x:1/", "cat/x:1/=", "cat/x[_flag]", "cat/x[+flag]", "cat/x[@foo]"} {
		if _, err := ParseAtom(raw); !errors.Is(err, ErrInvalidData) {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestPMSLongVersion(t *testing.T) {
	n := strings.Repeat("9", 5000)
	for _, prefix := range []string{"", "1.", "1-r", "1_pre", "1" + strings.Repeat(".0", 4096) + ".", "1" + strings.Repeat("_rc", 4096)} {
		a, err := ParseVersion(prefix + n)
		b, other := ParseVersion(prefix + "1" + strings.Repeat("0", len(n)))
		if err != nil || other != nil || a.Compare(b) != -1 || b.Compare(a) != 1 {
			t.Errorf("incorrect ordering after %.16q", prefix)
		}
	}
}

func TestPMSMatchVersions(t *testing.T) {
	for _, tc := range []struct {
		pattern, version string
		want             bool
	}{
		{"=cat/pkg-5.2*", "5.22", false}, {"=cat/pkg-5.2*", "5.2.0", true},
		{"=cat/pkg-1_p*", "1_pre1", false}, {"=cat/pkg-1_p*", "1_p12", true},
		{"=cat/pkg-1_p01*", "1_p1_rc", true}, {"=cat/pkg-1-r1*", "1-r10", false},
		{"=cat/pkg-01.010*", "1.01.2", true}, {"~cat/pkg-01.010", "1.01-r4", true},
	} {
		a, err := ParseAtom(tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		match, err := a.Matches(PackageID{Category: "cat", Name: "pkg", Version: tc.version}, UseState{})
		if err != nil || match != tc.want {
			t.Errorf("%s against %s: %t, %v", tc.pattern, tc.version, match, err)
		}
	}
}

func BenchmarkPMSIdentity(b *testing.B) {
	for _, input := range []string{"dev-libs/foo-1.2_rc3-r2", "cat/" + strings.Repeat("x-1-", 128) + "end-1"} {
		b.Run(input[:6], func(b *testing.B) {
			for b.Loop() {
				if _, err := ParsePackageID(input); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestRevisionText(t *testing.T) {
	for _, s := range []string{"0001", "0", strings.Repeat("7", 5000)} {
		v, err := ParseVersion("1-r" + s)
		if err != nil || v.RevisionText() != s {
			t.Fatalf("revision lost: %v", err)
		}
	}
	v, err := ParseVersion("1")
	if err != nil || v.RevisionText() != "0" {
		t.Fatal("implicit revision")
	}
}
