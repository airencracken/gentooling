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
