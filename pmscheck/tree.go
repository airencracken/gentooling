package pmscheck

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// TreeCase is a self-contained filesystem experiment. Args start with the
// case name followed by file:path:contents or link:path:target records.
type TreeCase struct {
	Name, Section string
	Args          []string
	Want          string
}

// TreeCases describes expected source identities before cache or visibility
// policy. Each fixture probes cat/pkg as well as the complete repository.
func TreeCases(api string) []TreeCase {
	if api != "7" && api != "8" && api != "9" {
		return nil
	}
	source := "EAPI=" + api + "\nSLOT=0\nDESCRIPTION=fixture\n"
	recipe := "file:repo/cat/pkg/pkg-1.ebuild:" + source
	eapi := "file:repo/profiles/eapi:" + api + "\n"
	list := "file:repo/profiles/categories:cat\n"
	master := "file:master/profiles/repo_name:master\n"
	masterAPI := "file:master/profiles/eapi:" + api + "\n"
	layout := "file:repo/metadata/layout.conf:masters = master\n"
	empty := "eapi=" + api
	one := empty + " cat/pkg-1"
	var cases []TreeCase
	add := func(name, section, want string, entries ...string) {
		args := []string{name, "file:repo/profiles/repo_name:repo\n"}
		cases = append(cases, TreeCase{name, section, append(args, entries...), want})
	}
	add("ordinary", "4.3", one+" cat/pkg-2-r1", eapi, list, recipe, "file:repo/cat/pkg/pkg-2-r1.ebuild:"+source)
	add("linked", "4", one, eapi, list, "link:repo/cat:../category", "link:category/pkg:../package", "link:package/pkg-1.ebuild:../recipe", "file:recipe:"+source)
	add("parent-link", "4", one, eapi, list, "link:repo/cat/pkg/way:../../../actual/sub", "file:actual/sub/file:", "file:actual/recipe:"+source, "link:repo/cat/pkg/pkg-1.ebuild:way/../recipe")
	add("linked-policy", "4", one, "link:repo/profiles/eapi:../../api", "file:api:"+api+"\n", "link:repo/profiles/categories:../../cats", "file:cats:cat\n", recipe, "file:repo/other/pkg/pkg-1.ebuild:"+source)
	add("implicit", "4.1", one, eapi, recipe, "file:repo/README:", "file:repo/metadata/pkg/pkg-1.ebuild:"+source, "file:repo/profiles/pkg/pkg-1.ebuild:"+source, "file:repo/licenses/pkg/pkg-1.ebuild:"+source, "file:repo/scripts/pkg/pkg-1.ebuild:"+source, "file:repo/eclass/pkg/pkg-1.ebuild:"+source)
	add("excluded", "4.1", empty, eapi, "file:repo/profiles/categories:other\n", recipe)
	add("empty-list", "4.1", empty, eapi, "file:repo/profiles/categories:", recipe)
	add("hidden", "4.2", one, eapi, list, recipe, "file:repo/cat/CVS/CVS-1.ebuild:"+source, "link:repo/cat/.hidden:.hidden")
	add("missing-category", "4.2", empty, eapi, list)
	add("misnamed", "4.3", one, eapi, list, recipe, "file:repo/cat/pkg/other-2.ebuild:"+source, "file:repo/cat/pkg/pkg-bad.ebuild:"+source, "file:repo/cat/pkg/pkg-2.ebuild.old:"+source)
	add("empty-package", "4.3", empty, eapi, list, "file:repo/cat/pkg/files/pkg-2.ebuild:"+source, "file:repo/cat/pkg/pkg-1.ebuild/child:")
	add("missing-package", "4.3", empty, eapi, list, "file:repo/cat/README:")
	add("dangling", "4.3", empty, eapi, list, "link:repo/cat/pkg/pkg-1.ebuild:missing", "file:repo/cat/pkg/file:", "link:repo/cat/pkg/pkg-2.ebuild:file/sub")
	add("master-list", "4.4", one, eapi, recipe, master, masterAPI, layout, "file:repo/profiles/categories:other\n", "link:master/profiles/categories:../../cats", "file:cats:cat\n")
	add("fallback", "4.4", "eapi=0 cat/pkg-1", recipe, master, masterAPI, layout, list)
	add("unsupported", "4.4", "unsupported", "file:repo/profiles/eapi:future\n", recipe, list)
	add("unsupported-master", "4.4", "unsupported", eapi, recipe, master, "file:master/profiles/eapi:future\n", layout, list)
	add("unknown", "4.4", one, eapi, recipe, list, "file:repo/profiles/extra:invalid", "link:repo/profiles/unknown:unknown")
	return cases
}

// MatchTree permits replay only of exact catalog inputs. An adapter request
// cannot supply arbitrary filesystem instructions.
func MatchTree(api string, args []string) (TreeCase, bool) {
	for _, tc := range TreeCases(api) {
		if slices.Equal(tc.Args, args) {
			return tc, true
		}
	}
	return TreeCase{}, false
}

// MakeTree materializes a catalog case in a fresh private directory. The
// caller owns the returned directory and must remove it after use.
func MakeTree(api string, args []string) (string, error) {
	tc, ok := MatchTree(api, args)
	if !ok {
		return "", fmt.Errorf("unknown repository fixture")
	}
	return makeFixture(tc.Args[1:])
}

func makeFixture(records []string) (string, error) {
	root, err := os.MkdirTemp("", "pms-tree-")
	if err != nil {
		return "", err
	}
	for _, record := range records {
		parts := strings.SplitN(record, ":", 3)
		path := filepath.Join(root, parts[1])
		if err = os.MkdirAll(filepath.Dir(path), 0700); err == nil {
			if parts[0] == "link" {
				err = os.Symlink(parts[2], path)
			} else {
				err = os.WriteFile(path, []byte(parts[2]), 0600)
			}
		}
		if err != nil {
			os.RemoveAll(root)
			return "", err
		}
	}
	return root, nil
}
