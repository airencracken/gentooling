package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableSuite(t *testing.T) {
	if err := run("", "", "", false, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run("", "", "", true, nil, &out); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&out)
	counts := map[string]int{}
	for id := 1; ; id++ {
		var test trial
		if err := decoder.Decode(&test); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if test.ID != id || test.Want == "" || test.Section == "" {
			t.Fatalf("incomplete case %d", id)
		}
		if test.Op == "eclass" && test.EAPI != "9" {
			t.Fatalf("eclass rules in EAPI %s", test.EAPI)
		}
		if test.Op == "match" && test.EAPI == "7" && test.Section != "8.2.6.1" {
			t.Fatalf("incorrect operator reference %s", test.Section)
		}
		counts[test.EAPI]++
	}
	if counts["7"] != 5556 || counts["8"] != 5556 || counts["9"] != 5953 {
		t.Fatal(counts)
	}
}

func TestAnswersMustMatchExactly(t *testing.T) {
	tests := []trial{{request: request{ID: 1}, Want: "true"}, {request: request{ID: 2}, Want: "false"}}
	first := `{"id":1,"got":"true"}` + "\n"
	second := `{"id":2,"got":"false"}` + "\n"
	for _, raw := range []string{"", first, first + first, second + first, first + second + first, first + second + "!", strings.Replace(first+second, "false", "true", 1), first + `{"id":2,"got":"false","junk":1}`} {
		if err := verify(tests, strings.NewReader(raw), io.Discard); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	if err := verify(tests, strings.NewReader(first+second), io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestBadCorpus(t *testing.T) {
	for _, data := range []string{"[]", "null", "[{}]", `[{"op":"compare","section":"3.3","args":["1"],"want":"1"}]`, `[{"op":"cpv","section":"3.1.2","args":["a"],"want":"true"},{"op":"cpv","section":"3.1.2","args":["a"],"want":"false"}]`} {
		if _, err := cases([]byte(data)); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestAdapterProtocol(t *testing.T) {
	if mode := os.Getenv("GENTOOLING_PMSCHECK_TEST_CHILD"); mode != "" {
		d := json.NewDecoder(os.Stdin)
		d.DisallowUnknownFields()
		e := json.NewEncoder(os.Stdout)
		for {
			var r request
			if err := d.Decode(&r); err == io.EOF {
				break
			} else if err != nil {
				os.Exit(2)
			}
			got, err := evaluate(r)
			if err != nil || e.Encode(response{r.ID, got}) != nil {
				os.Exit(3)
			}
		}
		if mode == "fail" {
			os.Exit(4)
		}
		os.Exit(0)
	}
	for _, mode := range []string{"pass", "fail"} {
		t.Setenv("GENTOOLING_PMSCHECK_TEST_CHILD", mode)
		err := run("", "", "", false, []string{os.Args[0], "-test.run=^TestAdapterProtocol$"}, io.Discard)
		if (err == nil) != (mode == "pass") {
			t.Errorf("%s: %v", mode, err)
		}
	}
}

func TestScopedRun(t *testing.T) {
	var out bytes.Buffer
	if err := run("", "match", "", false, nil, &out); err != nil || out.String() != "Passed 60 cases for match only.\n" {
		t.Fatalf("scope %v %q", err, out.String())
	}
	if err := run("", "typo", "", false, nil, io.Discard); err == nil {
		t.Fatal("unknown operation passed")
	}
}

func TestEditionScope(t *testing.T) {
	for _, tc := range []struct {
		op, eapi string
		count    int
		section  string
	}{
		{"use-match", "7", 826, "8.2.6.4"},
		{"use-match", "8", 826, "8.3.4"},
		{"slot-match", "7", 50, "8.2.6.3"},
		{"slot-match", "9", 50, "8.3.3"},
		{"source-atom", "8", 47, ""},
		{"required-use", "7", 792, ""},
		{"profile-policy", "9", 18, ""},
		{"license-match", "9", 256, ""},
		{"license-files", "8", 44, "7.3"},
		{"license-syntax", "7", 30, "8.2"},
		{"required-use-syntax", "8", 30, "8.2"},
		{"", "9", 5953, ""},
	} {
		var out bytes.Buffer
		if err := run("", tc.op, tc.eapi, true, nil, &out); err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(&out)
		prev := 0
		for i := 0; i < tc.count; i++ {
			var row trial
			if err := dec.Decode(&row); err != nil {
				t.Fatal(err)
			}
			if row.ID <= prev || row.EAPI != tc.eapi || tc.op != "" && row.Op != tc.op || tc.section != "" && row.Section != tc.section {
				t.Fatalf("wrong case for %+v: %+v", tc, row)
			}
			prev = row.ID
		}
		if err := dec.Decode(new(trial)); err != io.EOF {
			t.Fatalf("extra cases for %+v", tc)
		}
	}
	for _, api := range []string{"6", "07", "10"} {
		if err := run("", "", api, false, nil, io.Discard); err == nil {
			t.Errorf("unknown EAPI %s passed", api)
		}
	}
	if err := run("", "eclass", "8", true, nil, io.Discard); err == nil {
		t.Fatal("empty selection passed")
	}
}

func TestRecordedComparisons(t *testing.T) {
	const row = `{"id":4,"eapi":"8","section":"8.2.3","op":"license-match","args":["MIT","x","x","MIT"],"want":"true"}`
	second := strings.Replace(row, `"id":4`, `"id":7`, 1)
	for _, text := range []string{"", row + row, second + row, row + "!", strings.Replace(row, "8.2.3", "bad", 1), strings.Replace(row, `"8"`, `"08"`, 1), strings.Replace(row, "license-match", "unknown", 1), strings.Replace(row, `,"MIT"]`, `]`, 1), strings.Replace(row, "true", "maybe", 1), strings.Replace(row, "}", `,"got":"true"}`, 1)} {
		if _, err := readTrials(strings.NewReader(text)); err == nil {
			t.Errorf("accepted %s", text)
		}
	}
	file := filepath.Join(t.TempDir(), "cases.jsonl")
	raw := row + "\n" + second + "\n"
	if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(file, "", "8", false, nil, &out); err != nil || out.String() != "Matched 2 supplied answers.\n" {
		t.Fatalf("%v %q", err, out.String())
	}
	out.Reset()
	if err := run(file, "", "", true, nil, &out); err != nil {
		t.Fatal(err)
	}
	if got, err := readTrials(&out); err != nil || len(got) != 2 || got[1].ID != 7 {
		t.Fatalf("%v %+v", err, got)
	}
	if err := run(file, "", "9", false, nil, &out); err == nil {
		t.Fatal("empty filter passed")
	}
	if err := os.WriteFile(file, []byte(strings.Replace(raw, "true", "false", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(file, "", "", false, nil, &out); err == nil {
		t.Fatal("wrong answer passed")
	}
}

func TestProfileStackReplay(t *testing.T) {
	var output bytes.Buffer
	if err := run("", "profile-stack", "", true, nil, &output); err != nil {
		t.Fatal(err)
	}
	trials, err := readTrials(&output)
	if err != nil || len(trials) != 342 {
		t.Fatalf("read %d cases: %v", len(trials), err)
	}
	counts := map[string]int{}
	for _, tc := range trials {
		counts[tc.EAPI]++
		if tc.Section != "5.3.1" || tc.Op != "profile-stack" {
			t.Fatalf("bad trial: %+v", tc)
		}
		got, err := evaluate(tc.request)
		if err != nil || got != tc.Want {
			t.Errorf("case %d got %q, %v; want %q", tc.ID, got, err, tc.Want)
		}
	}
	for _, api := range []string{"7", "8", "9"} {
		if counts[api] != 114 {
			t.Errorf("EAPI %s got %d cases", api, counts[api])
		}
	}
	for _, args := range [][]string{nil, {"tokens", "USE"}, {"wrong", "USE", "USE=foo"}, {"tokens", "?", "USE=foo"}, {"literal", "NAME", "NAME"}, {"tokens", "USE", "=x"}} {
		if validVector(vector{"5.3.1", "profile-stack", args, "value="}) {
			t.Errorf("accepted %q", args)
		}
	}
}

func TestTreeReplay(t *testing.T) {
	var exported bytes.Buffer
	if err := run("", "tree", "", true, nil, &exported); err != nil {
		t.Fatal(err)
	}
	tests, err := readTrials(&exported)
	if err != nil || len(tests) != 54 {
		t.Fatalf("trees: %d, %v", len(tests), err)
	}
	for _, tc := range tests {
		if got, err := evaluate(tc.request); err != nil || got != tc.Want {
			t.Errorf("%s/%s got %q, want %q (%v)", tc.EAPI, tc.Args[0], got, tc.Want, err)
		}
	}
	bad := tests[0]
	bad.Args = append(bad.Args, "file:../outside:forbidden")
	if err := json.NewEncoder(&exported).Encode(bad); err != nil {
		t.Fatal(err)
	}
	if _, err := readTrials(&exported); err == nil {
		t.Fatal("accepted arbitrary file instruction")
	}
}

func TestHeaderReplay(t *testing.T) {
	var exported bytes.Buffer
	if err := run("", "eapi-header", "", true, nil, &exported); err != nil {
		t.Fatal(err)
	}
	rows, err := readTrials(&exported)
	if err != nil || len(rows) != 72 {
		t.Fatalf("%d rows: %v", len(rows), err)
	}
	for _, row := range rows {
		if got, err := evaluate(row.request); err != nil || got != row.Want {
			t.Errorf("case %d: got %q want %q, %v", row.ID, got, row.Want, err)
		}
	}
}
