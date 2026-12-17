package eapiaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComparisonFlow(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	root := t.TempDir()
	write := func(path, data string) {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.org/sample\n\ngo 1.24\n")
	write("reader/input.go", `package reader
type Package struct { EAPI string }
func Read(p Package)(string,error){return p.EAPI,nil}
func Allowed(label string)bool{return label=="7"||label=="9"}
`)
	write("app.go", `package sample
import other "example.org/sample/reader"
func check(p other.Package) bool{
	name,_:=other.Read(p)
	x:=name
	return other.Allowed(x)
}
func unrelated(version string)bool{return version>"7"}
`)
	findings, err := Check(t.Context(), root, "./...")
	if err != nil || len(findings) != 0 {
		t.Fatalf("controls %v %v", findings, err)
	}
	write("reader/input.go", `package reader
import ("strconv";"strings")
type Package struct { EAPI string }
func Read(p Package)(string,error){return p.EAPI,nil}
func Allowed(label string)bool{
	n,_:=strconv.Atoi(label)
	return n>7||label<"8"||strings.EqualFold(label,"custom")
}
func raw(values map[string]string)bool{
	key:=values["EAPI"]
	return strings.Compare("9",key)>=0
}
`)
	findings, err = Check(t.Context(), root, "./...")
	if err != nil || len(findings) != 4 {
		t.Fatalf("mutations %v %v", findings, err)
	}
	for _, op := range []string{"strconv.Atoi", "<", "strings.EqualFold", "strings.Compare"} {
		if !strings.Contains(strings.Join(findings, "\n"), "used with "+op) {
			t.Error(op, findings)
		}
	}
}

func TestNoAuditInput(t *testing.T) {
	if _, err := Check(t.Context(), t.TempDir()); err == nil {
		t.Fatal("empty audit passed")
	}
}

// Keep the fixtures as real modules. In particular a method reached through
// an interface in another package has different go/types objects at each end.
func TestIndirectComparisons(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "other"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"go.mod": "module example.org/indirect\n\ngo 1.24\n",
		"other/api.go": `package other
type Rule interface { Accept(string) bool }
type Bad struct{}
func (*Bad) Accept(s string)bool { return s >= "8" }
type Alias struct{}
func (Alias) Accept(s string)bool { return s <= "7" }
type Good struct{}
func (Good) Accept(s string)bool { return s == "8" }
func Via(r Rule, name string)bool { return r.Accept(name) }
func Apply(f func(string)bool,s string)bool {return f(s)}
func From() func(string)string { return func(x string)string{return x} }
func Order(s string)bool {return s < "9"}
`,
		"check.go": `package indirect
import ("strings"; "strconv"; "example.org/indirect/other")
type data struct{ EAPI string }
var alias = strconv.Atoi
var less = func(label string) bool {return label > "7"}
func check(p data) {
	_,_ = alias(p.EAPI)
	less(p.EAPI)
	other.Apply(other.Order, p.EAPI)
	other.Via(&other.Bad{}, p.EAPI)
	var checker other.Rule=other.Alias{}
	saved := checker.Accept
	saved(p.EAPI)
	convert:=other.From()
	_ = strings.ToUpper(convert(p.EAPI))
	var fn other.Rule=other.Good{}
	_ = fn.Accept(p.EAPI)
	_ = strings.EqualFold("x",([]string{p.EAPI})[0])
	vals:=map[string]string{}
	vals["field"]=p.EAPI
	for _, item:=range vals { _ = strings.HasPrefix(item,"8") }
	compare:=strings.Compare
	_ = compare("8",p.EAPI)
}
type unrelated struct{}
func (unrelated) Accept(version string)bool {return version < "1"}
func controls(p data, v string) string {
	var r other.Rule=unrelated{}
	_ = r.Accept(v)
	numbers:=[]string{v}
	_ = numbers[0] < "2"
	_ = map[string]int{"8":1}[p.EAPI] > 0
	_ = other.Apply(func(name string)bool{return name=="9"}, p.EAPI)
	_ = func()string{return p.EAPI}
	return v
}
func version(p data) bool{return controls(p,"2") < "3"}
`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Check(t.Context(), root, "./...")
	if err != nil {
		t.Fatal(err)
	}
	ops := map[string]int{}
	for _, line := range got {
		_, op, _ := strings.Cut(line, "used with ")
		ops[op]++
	}
	want := []string{"strconv.Atoi", ">", "<", ">=", "<=", "strings.ToUpper", "strings.EqualFold", "strings.HasPrefix", "strings.Compare"}
	for _, op := range want {
		if ops[op] != 1 {
			t.Errorf("%q: got %d, want one", op, ops[op])
		}
	}
	if len(got) != len(want) || t.Failed() {
		t.Fatalf("findings: %v", got)
	}
}

func TestFieldIdentity(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.org/fields\n\ngo 1.24\n"), 0644); err != nil {
		t.Fatal(err)
	}
	body := `package fields
import ("strings";"cmp";"slices")
type box struct { label string; apply func(string)string }
func alias(m map[string]string) map[string]string{return m}
func check(EAPI,version string) {
	values:=alias(map[string]string{"field":EAPI,"version":version})
	_ = strings.TrimSpace(values["field"]) == ""
	_ = strings.TrimSpace(values["field"]) == "8"
	for _,key:=range []string{"EAPI","SLOT"} { _ = values[key] > "7" }
	for _,key:=range []string{"version","slot"} { _ = values[key] < "8" }
	for _,key:=range []string{"slot"} { key="field"; _ = strings.ToLower(values[key]) }
	check:=box{label:EAPI,apply:func(s string)string{return s}}
	_ = cmp.Less(check.apply(check.label), "8")
	unrelated:=box{label:version}
	_ = unrelated.label < "8"
	_ = values["version"] < "8"
	slices.Sort([]string{version,EAPI})
}
`
	if err := os.WriteFile(filepath.Join(root, "check.go"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := Check(t.Context(), root, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"strings.TrimSpace", ">", "strings.ToLower", "cmp.Less", "slices.Sort"} {
		if strings.Count(strings.Join(got, "\n"), "used with "+op) != 1 {
			t.Errorf("expected one %s, got %v", op, got)
		}
	}
	if len(got) != 5 {
		t.Fatal(got)
	}
}
