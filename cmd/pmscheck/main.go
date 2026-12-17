// Command pmscheck exercises the repository's portable PMS cases.
// With no adapter, it runs against Gentooling itself.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/airencracken/gentooling"
	"github.com/airencracken/gentooling/pmscheck"
)

//go:embed identity.json
var catalog []byte

type vector struct {
	Section string   `json:"section"`
	Op      string   `json:"op"`
	Args    []string `json:"args"`
	Want    string   `json:"want"`
}

type request struct {
	ID   int      `json:"id"`
	EAPI string   `json:"eapi"`
	Op   string   `json:"op"`
	Args []string `json:"args"`
}

type trial struct {
	request
	Section string `json:"section"`
	Want    string `json:"want"`
}

type response struct {
	ID  int    `json:"id"`
	Got string `json:"got"`
}

var syntax = map[string]func(string) bool{
	"category": gentooling.ValidCategoryName, "package": gentooling.ValidPackageName,
	"slot": gentooling.ValidSlotName, "repository": gentooling.ValidRepositoryName,
	"use": gentooling.ValidUseName, "eclass": gentooling.ValidEclassName,
	"license": gentooling.ValidLicenseName, "keyword": gentooling.ValidKeywordName,
	"eapi":    gentooling.ValidEAPIName,
	"cpv":     func(s string) bool { _, err := gentooling.ParsePackageID(s); return err == nil },
	"version": func(s string) bool { _, err := gentooling.ParseVersion(s); return err == nil },
}

var sectionNumber = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

// The header expression permits leading punctuation even when the resulting
// identifier fails the separate name grammar in PMS 3.1.
var headerValue = regexp.MustCompile(`^[A-Za-z0-9+_.-]+$`)

func validVector(row vector) bool {
	valid := row.Want == "true" || row.Want == "false"
	switch row.Op {
	case "eapi-header":
		valid = len(row.Args) == 1 && headerValue.MatchString(row.Want)
	case "tree", "profile-policy":
		valid = len(row.Args) > 1 && row.Want != ""
	case "profile-stack":
		valid = validProfileVector(row)
	case "compare":
		valid = len(row.Args) == 2 && (row.Want == "-1" || row.Want == "0" || row.Want == "1")
	case "source-atom":
		valid = valid && len(row.Args) == 1
	case "required-use", "license-files":
		valid = valid && len(row.Args) == 3
	case "use-match", "license-match":
		valid = valid && len(row.Args) == 4
	case "match", "slot-match", "required-use-syntax", "license-syntax":
		valid = valid && len(row.Args) == 2
	default:
		valid = valid && syntax[row.Op] != nil && len(row.Args) == 1
	}
	return valid && sectionNumber.MatchString(row.Section)
}

// A recorded comparison can repeat an input on several package versions.
// Keep its original IDs and answers separate from the built-in cases.
func readTrials(input io.Reader) ([]trial, error) {
	d := json.NewDecoder(input)
	d.DisallowUnknownFields()
	var tests []trial
	last := 0
	for {
		var t trial
		if err := d.Decode(&t); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("record %d: %w", len(tests)+1, err)
		}
		if t.ID <= last || (t.EAPI != "7" && t.EAPI != "8" && t.EAPI != "9") ||
			t.Op == "eclass" && t.EAPI != "9" || !validVector(vector{t.Section, t.Op, t.Args, t.Want}) {
			return nil, fmt.Errorf("invalid comparison record %d", len(tests)+1)
		}
		if t.Op == "profile-policy" {
			if _, ok := pmscheck.MatchPolicy(t.EAPI, t.Args); !ok {
				return nil, fmt.Errorf("unknown policy case %d", t.ID)
			}
		}
		if t.Op == "tree" {
			if _, ok := pmscheck.MatchTree(t.EAPI, t.Args); !ok {
				return nil, fmt.Errorf("unknown tree case %d", t.ID)
			}
		}
		tests = append(tests, t)
		last = t.ID
	}
	if len(tests) == 0 {
		return nil, fmt.Errorf("empty comparison input")
	}
	return tests, nil
}

func cases(data []byte) ([]trial, error) {
	var rows []vector
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("empty corpus")
	}
	rows = append(rows, boundaries()...)
	rows = append(rows, dependencies()...)
	rows = append(rows, groupCases()...)
	rows = append(rows, profileVectors()...)
	seen := map[string]bool{}
	for i, row := range rows {
		key := fmt.Sprintf("%s %q", row.Op, row.Args)
		if !validVector(row) || seen[key] {
			return nil, fmt.Errorf("invalid or duplicate case %d (%s)", i+1, key)
		}
		seen[key] = true
	}
	var tests []trial
	for _, api := range []string{"7", "8", "9"} {
		for _, row := range rows {
			section := row.Section
			if api != "9" {
				switch row.Op {
				case "eclass":
					continue
				case "license":
					section = "3.1.6"
				case "keyword":
					section = "3.1.7"
				case "eapi":
					section = "3.1.8"
				}
			}
			if api == "7" {
				section = strings.Replace(section, "8.3.", "8.2.6.", 1)
			}
			tests = append(tests, trial{request{len(tests) + 1, api, row.Op, row.Args}, section, row.Want})
		}
		for _, tc := range pmscheck.TreeCases(api) {
			tests = append(tests, trial{request{len(tests) + 1, api, "tree", tc.Args}, tc.Section, tc.Want})
		}
	}
	for _, api := range []string{"7", "8", "9"} {
		for _, tc := range pmscheck.HeaderCases(api) {
			tests = append(tests, trial{request{len(tests) + 1, api, "eapi-header", []string{tc.Source}}, "7.3.1", tc.Want})
		}
	}
	for _, api := range []string{"7", "8", "9"} {
		for _, tc := range pmscheck.DirectUseChoices() {
			args := []string{tc.Expression, tc.IUSE, tc.Use}
			tests = append(tests, trial{request{len(tests) + 1, api, "required-use", args}, tc.Section, strconv.FormatBool(tc.Want)})
		}
	}
	// Keep the original three blocks of 18 policy IDs stable.
	for _, extra := range []bool{false, true} {
		for _, api := range []string{"7", "8", "9"} {
			for i, tc := range pmscheck.PolicyCases(api) {
				if (i >= 18) == extra {
					tests = append(tests, trial{request{len(tests) + 1, api, "profile-policy", tc.Args}, tc.Section, tc.Want})
				}
			}
		}
	}
	return tests, nil
}

func evaluate(r request) (string, error) {
	if check := syntax[r.Op]; check != nil {
		return strconv.FormatBool(check(r.Args[0])), nil
	}
	switch r.Op {
	case "eapi-header":
		return gentooling.ReadEbuildEAPI(strings.NewReader(r.Args[0]))
	case "profile-policy":
		return policyAnswer(r)
	case "tree":
		return treeAnswer(r)
	case "profile-stack":
		return profileAnswer(r.Args), nil
	case "required-use", "required-use-syntax":
		expr, err := gentooling.ParseRequiredUse(r.Args[0], flagSet(r.Args[1]))
		if r.Op == "required-use-syntax" {
			return strconv.FormatBool(err == nil), nil
		}
		if err != nil {
			return "", err
		}
		return strconv.FormatBool(expr.Matches(flagSet(r.Args[2]))), nil
	case "license-match", "license-syntax", "license-files":
		expr, err := gentooling.ParseLicense(r.Args[0], flagSet(r.Args[1]))
		if r.Op == "license-syntax" {
			return strconv.FormatBool(err == nil), nil
		}
		if err != nil {
			return "", err
		}
		if r.Op == "license-files" {
			files := flagSet(r.Args[2])
			for _, name := range expr.Names() {
				if !files[name] {
					return "false", nil
				}
			}
			return "true", nil
		}
		return strconv.FormatBool(expr.Matches(flagSet(r.Args[2]), flagSet(r.Args[3]))), nil
	case "source-atom":
		_, err := gentooling.ParseSourceAtom(r.Args[0])
		return strconv.FormatBool(err == nil), nil
	case "slot-match", "use-match":
		id := gentooling.PackageID{Category: "cat", Name: "pkg", Version: "1"}
		var use gentooling.UseState
		var a gentooling.Atom
		var err error
		if r.Op == "slot-match" {
			id.Slot, id.Subslot, _ = strings.Cut(r.Args[1], "/")
			a, err = gentooling.ParseAtom(r.Args[0])
		} else {
			use = gentooling.UseState{Declared: flagSet(r.Args[1]), Enabled: flagSet(r.Args[2]), Caller: flagSet(r.Args[3])}
			a, err = gentooling.ParseSourceAtom(r.Args[0])
		}
		if err != nil {
			return "", err
		}
		ok, err := a.Matches(id, use)
		return strconv.FormatBool(ok), err
	}
	b, err := gentooling.ParseVersion(r.Args[1])
	if err != nil {
		return "", err
	}
	if r.Op == "compare" {
		a, err := gentooling.ParseVersion(r.Args[0])
		if err != nil {
			return "", err
		}
		return strconv.Itoa(a.Compare(b)), nil
	}
	a, err := gentooling.ParseAtom(r.Args[0])
	if err != nil {
		return "", err
	}
	ok, err := a.Matches(gentooling.PackageID{Category: "cat", Name: "pkg", Version: b.Raw}, gentooling.UseState{})
	return strconv.FormatBool(ok), err
}

func verify(tests []trial, answers io.Reader, report io.Writer) error {
	d := json.NewDecoder(answers)
	d.DisallowUnknownFields()
	failed := 0
	for _, test := range tests {
		var answer response
		if err := d.Decode(&answer); err != nil {
			return fmt.Errorf("answer for case %d: %w", test.ID, err)
		}
		if answer.ID != test.ID || answer.Got == "" {
			return fmt.Errorf("expected answer for case %d, got %+v", test.ID, answer)
		}
		if answer.Got != test.Want {
			failed++
			fmt.Fprintf(report, "case %d PMS %s §%s %s %.128q got %.100q, want %q\n", test.ID, test.EAPI, test.Section, test.Op, test.Args, answer.Got, test.Want)
		}
	}
	if err := d.Decode(new(json.RawMessage)); err != io.EOF {
		return fmt.Errorf("unexpected output after final answer")
	}
	if failed != 0 {
		return fmt.Errorf("%d of %d cases failed", failed, len(tests))
	}

	return nil
}

func run(path, op, eapi string, export bool, cmd []string, out io.Writer) error {
	var tests []trial
	var err error
	if path == "" {
		tests, err = cases(catalog)
	} else {
		f, openErr := os.Open(path)
		if openErr != nil {
			return openErr
		}
		tests, err = readTrials(f)
		if closeErr := f.Close(); closeErr != nil && err == nil {
			return closeErr
		}
	}
	if err != nil {
		return err
	}
	if op != "" || eapi != "" {
		selected := tests[:0]
		for _, t := range tests {
			if (op == "" || t.Op == op) && (eapi == "" || t.EAPI == eapi) {
				selected = append(selected, t)
			}
		}
		if len(selected) == 0 {
			return fmt.Errorf("no cases for operation %q and EAPI %q", op, eapi)
		}
		tests = selected
	}
	var answers bytes.Buffer
	switch {
	case export:
		if len(cmd) > 0 {
			return fmt.Errorf("choose either -export or a command")
		}
		enc := json.NewEncoder(out)
		for _, t := range tests {
			if err := enc.Encode(t); err != nil {
				return err
			}
		}
		return nil
	case len(cmd) == 0:
		enc := json.NewEncoder(&answers)
		for _, t := range tests {
			got, err := evaluate(t.request)
			if err != nil {
				return fmt.Errorf("case %d: %w", t.ID, err)
			}
			if err := enc.Encode(response{t.ID, got}); err != nil {
				return err
			}
		}
	default:
		var input bytes.Buffer
		enc := json.NewEncoder(&input)
		for _, t := range tests {
			if err := enc.Encode(t.request); err != nil {
				return err
			}
		}
		adapter := exec.Command(cmd[0], cmd[1:]...)
		adapter.Stdin, adapter.Stdout, adapter.Stderr = &input, &answers, os.Stderr
		if err := adapter.Run(); err != nil {
			return fmt.Errorf("adapter: %w", err)
		}
	}
	if err := verify(tests, &answers, out); err != nil {
		return err
	}
	if path != "" {
		fmt.Fprintf(out, "Matched %d supplied answers.\n", len(tests))
	} else if eapi != "" {
		fmt.Fprintf(out, "Passed %d cases for EAPI %s", len(tests), eapi)
		if op != "" {
			fmt.Fprintf(out, " (%s)", op)
		}
		fmt.Fprintln(out, ".")
	} else if op == "" {
		fmt.Fprintf(out, "Passed %d PMS cases across EAPIs 7, 8 and 9.\n", len(tests))
	} else {
		fmt.Fprintf(out, "Passed %d cases for %s only.\n", len(tests), op)
	}
	return nil
}

func main() {
	path := flag.String("cases", "", "use a JSON Lines comparison file instead of built-in cases")
	eapi := flag.String("eapi", "", "run only this EAPI (7, 8 or 9)")
	op := flag.String("op", "", "run only this operation (default all)")
	export := flag.Bool("export", false, "write JSON Lines cases, expected answers and PMS sections")
	flag.Parse()
	if err := run(*path, *op, *eapi, *export, flag.Args(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
