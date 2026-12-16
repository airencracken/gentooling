package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func TestPortableSuite(t *testing.T) {
	if err := run("", false, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run("", true, nil, &out); err != nil {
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
	if counts["7"] != 3307 || counts["8"] != 3307 || counts["9"] != 3704 {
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
		err := run("", false, []string{os.Args[0], "-test.run=^TestAdapterProtocol$"}, io.Discard)
		if (err == nil) != (mode == "pass") {
			t.Errorf("%s: %v", mode, err)
		}
	}
}

func TestScopedRun(t *testing.T) {
	var out bytes.Buffer
	if err := run("match", false, nil, &out); err != nil || out.String() != "Passed 60 cases for match only.\n" {
		t.Fatalf("scope %v %q", err, out.String())
	}
	if err := run("typo", false, nil, io.Discard); err == nil {
		t.Fatal("unknown operation passed")
	}
}
