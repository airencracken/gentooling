package gentooling_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/airencracken/gentooling"
)

func ExampleParseRequiredUse() {
	declared := map[string]bool{"gui": true, "gtk": true, "qt": true}
	expr, err := gentooling.ParseRequiredUse("gui? ( ^^ ( gtk qt ) )", declared)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(expr.Matches(map[string]bool{"gui": true}))
	fmt.Println(expr.Matches(map[string]bool{"gui": true, "qt": true}))
	// Output:
	// false
	// true
}

func TestExpressionsValidateBeforeSelection(t *testing.T) {
	for _, bad := range []string{
		"()", "( )", "|| ( )", "a? ( )", "( a", "a )", "a?", "(a )", "|| ( a b)", "|| || ( a )",
		"|| ( a off? ( missing? ( b ) ) )", "off? ( !!!a )", "!_bad? ( a )", "!!a? ( a )", "a\x00b",
	} {
		domain := map[string]bool{"off": false, "a": true, "b": true}
		if _, err := gentooling.ParseRequiredUse(bad, domain); !errors.Is(err, gentooling.ErrInvalidData) {
			t.Errorf("REQUIRED_USE %q: %v", bad, err)
		}
		if _, err := gentooling.ParseLicense(bad, domain); !errors.Is(err, gentooling.ErrInvalidData) {
			t.Errorf("LICENSE %q: %v", bad, err)
		}
	}
	for _, raw := range []string{"!a", "?? ( a b )", "^^ ( a b )", "a@b"} {
		if _, err := gentooling.ParseRequiredUse(raw, nil); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
		if _, err := gentooling.ParseLicense(raw, nil); !errors.Is(err, gentooling.ErrInvalidData) {
			t.Errorf("accepted license %s", raw)
		}
	}
	for _, raw := range []string{"_x", "GPL-2.0+"} {
		if _, err := gentooling.ParseLicense(raw, map[string]bool{}); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
		if _, err := gentooling.ParseRequiredUse(raw, nil); !errors.Is(err, gentooling.ErrInvalidData) {
			t.Errorf("accepted flag %s", raw)
		}
	}
	if _, err := gentooling.ParseRequiredUse("x", map[string]bool{}); !errors.Is(err, gentooling.ErrInvalidData) {
		t.Error("unknown flag in empty domain")
	}
}

func TestImmediateChoices(t *testing.T) {
	domain := map[string]bool{"x": false, "y": false}
	req, err := gentooling.ParseRequiredUse("^^ ( x? ( y ) !x? ( !y ) )", domain)
	if err != nil {
		t.Fatal(err)
	}
	license, err := gentooling.ParseLicense("|| ( x? ( MIT BSD ) !x? ( ZLIB ) )", domain)
	if err != nil {
		t.Fatal(err)
	}
	clear(domain)
	for _, x := range []bool{true, false, true} {
		for _, y := range []bool{false, true} {
			use := map[string]bool{"x": x, "y": y}
			if req.Matches(use) != (x == y) {
				t.Errorf("wrong required USE for %v", use)
			}
			accepted := map[string]bool{"MIT": true, "BSD": y}
			if license.Matches(use, accepted) != (x && y) {
				t.Errorf("wrong license for %v", use)
			}
		}
	}
}

func TestDeepChoices(t *testing.T) {
	const depth = 65536
	nested := strings.Repeat("( ", depth) + "a" + strings.Repeat(" )", depth)
	expr, err := gentooling.ParseRequiredUse("|| ( b? ( "+nested+" ) c )", nil)
	if err != nil {
		t.Fatal(err)
	}
	if expr.Matches(map[string]bool{"a": true}) || !expr.Matches(map[string]bool{"a": true, "b": true}) || !expr.Matches(map[string]bool{"c": true}) {
		t.Fatal("lost group boundary")
	}
	if _, err := gentooling.ParseRequiredUse(nested[:len(nested)-1], nil); !errors.Is(err, gentooling.ErrInvalidData) {
		t.Fatal("accepted unclosed group")
	}
}

func TestLicenseNames(t *testing.T) {
	expr, err := gentooling.ParseLicense("MIT || ( a? ( BSD ) !a? ( MIT ISC ) )", nil)
	if err != nil {
		t.Fatal(err)
	}
	names := expr.Names()
	if strings.Join(names, " ") != "MIT BSD ISC" {
		t.Fatal(names)
	}
	names[0] = "changed"
	if expr.Names()[0] != "MIT" {
		t.Fatal("Names exposes internal data")
	}
	var empty gentooling.LicenseExpression
	if len(empty.Names()) != 0 {
		t.Fatal("empty license has file references")
	}
}
