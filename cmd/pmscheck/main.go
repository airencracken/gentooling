// Command pmscheck exercises the repository's portable identity cases.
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
	"strconv"

	"github.com/airencracken/gentooling"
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

func cases(data []byte) ([]trial, error) {
	var rows []vector
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("empty corpus")
	}
	rows = append(rows, boundaries()...)
	seen := map[string]bool{}
	for i, row := range rows {
		key := fmt.Sprintf("%s %q", row.Op, row.Args)
		valid := row.Want == "true" || row.Want == "false"
		switch row.Op {
		case "compare":
			valid = len(row.Args) == 2 && (row.Want == "-1" || row.Want == "0" || row.Want == "1")
		case "match":
			valid = valid && len(row.Args) == 2
		default:
			valid = valid && syntax[row.Op] != nil && len(row.Args) == 1
		}
		if !valid || row.Section == "" || seen[key] {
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
			if api == "7" && row.Op == "match" {
				section = "8.2.6.1"
			}
			tests = append(tests, trial{request{len(tests) + 1, api, row.Op, row.Args}, section, row.Want})
		}
	}
	return tests, nil
}

func evaluate(r request) (string, error) {
	if check := syntax[r.Op]; check != nil {
		return strconv.FormatBool(check(r.Args[0])), nil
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

func run(op string, export bool, cmd []string, out io.Writer) error {
	tests, err := cases(catalog)
	if err != nil {
		return err
	}
	if op != "" {
		selected := tests[:0]
		for _, t := range tests {
			if t.Op == op {
				selected = append(selected, t)
			}
		}
		if len(selected) == 0 {
			return fmt.Errorf("no cases for operation %q", op)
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
	if op == "" {
		fmt.Fprintf(out, "Passed %d identity cases across EAPIs 7, 8 and 9.\n", len(tests))
	} else {
		fmt.Fprintf(out, "Passed %d cases for %s only.\n", len(tests), op)
	}
	return nil
}

func main() {
	op := flag.String("op", "", "run only this operation (default all)")
	export := flag.Bool("export", false, "write JSON Lines cases, expected answers and PMS sections")
	flag.Parse()
	if err := run(*op, *export, flag.Args(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
