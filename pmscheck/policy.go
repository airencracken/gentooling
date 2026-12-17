package pmscheck

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PolicyFlags is the complete IUSE of cat/pkg-1:0::gentoo.
const PolicyFlags = "base both drop forced global leaf ordinary order parent restored stable"

// PolicyCases varies the repository supplying the parent, the parent's
// explicit EAPI and the keywords that can admit the very same ebuild.
// Args contain a name, KEYWORDS, IUSE and the tree records in order.
func PolicyCases(api string) []TreeCase {
	if api != "7" && api != "8" && api != "9" {
		return nil
	}
	section := "5.2.11"
	if api == "9" {
		section = "5.2.12"
	}
	var cases, removals []TreeCase
	for _, row := range []struct{ name, top, parent, keywords, accept, mode, ref string }{
		{"owner-seven", "7", "", "amd64", "", "legacy", "5.2.2"},
		{"owner-eight", "8", "", "amd64", "", "legacy", "5.2.2"},
		{"owner-nine", "9", "", "amd64", "", "modern", "5.2.2"},
		{"explicit-eight", "9", "8", "amd64", "", "explicit", "5.2.2"},
		{"explicit-nine", "7", "9", "amd64", "", "modern", "5.2.2"},
		{"unknown-parent", "9", "future", "amd64", "", "reject", "5.2.2"},
		{"unknown-owner", "future", "9", "amd64", "", "reject", "5.2.2"},
		{"unknown-leaf", "9", "9", "amd64", "", "reject", "5.2.2"},
		{"system", api, api, "amd64", "", "explicit", "5.2.6"},
		{"disabled", "9", "9", "amd64", "", "modern", "5.2.10"},
		{"stable", "9", "9", "amd64 ~arm64", "", "modern", section},
		{"testing", "9", "9", "~amd64", "~amd64", "testing", section},
		{"also-testing", "9", "9", "amd64", "~amd64", "testing", section},
		{"foreign-testing", "9", "9", "amd64 ~arm64", "~arm64", "testing", section},
		{"foreign-stable", "9", "9", "arm64", "arm64", "modern", section},
		{"unlisted", "9", "9", "amd64 -*", "", "modern", section},
		{"all-testing", "9", "9", "amd64", "~*", "testing", section},
		{"unrestricted", "9", "9", "amd64", "**", "testing", section},
	} {
		leaf := api
		if row.name == "unknown-leaf" {
			leaf = "future"
		}
		middle := "9"
		if row.top == "9" {
			middle = "8"
		}
		args := []string{row.name, row.keywords, PolicyFlags,
			"file:usr/share/portage/config/make.globals:", "file:etc/portage/make.conf:",
			"link:etc/portage/make.profile:../../gentoo/profiles/leaf",
			"file:gentoo/profiles/repo_name:gentoo\n", "file:base/profiles/repo_name:base\n",
			"file:gentoo/profiles/eapi:" + api + "\n", "file:gentoo/profiles/leaf/eapi:" + leaf + "\n",
			"file:gentoo/profiles/leaf/parent:base:family/root\n",
			"file:base/profiles/eapi:" + row.top + "\n", "file:base/profiles/family/eapi:" + middle + "\n",
		}
		file := func(prefix, name, text string) { args = append(args, "file:"+prefix+name+":"+text+"\n") }
		const base = "base/profiles/family/root/"
		const child = "gentoo/profiles/leaf/"
		if row.parent != "" {
			file(base, "eapi", row.parent)
		}
		if row.accept != "" {
			file("etc/portage/", "package.accept_keywords", "=cat/pkg-1 "+row.accept)
		}
		file(base, "make.defaults", "ARCH=\"amd64\"\nUSE=\"base drop ordinary order restored stable\"")
		file(base, "packages", "*cat/base\ncat/legacy\n*cat/gone")
		packages := "-cat/base\n-*cat/gone\n*cat/leaf\ncat/legacy"
		if row.name == "system" {
			packages += "\n*cat/gone"
		}
		file(child, "packages", packages)
		if row.name == "system" {
			removals = removalCases(api, args, base, child)
		}
		file(base, "use.stable.force", "parent")
		file(base, "package.use.stable", "cat/pkg global")
		file(base, "package.use.mask", "cat/pkg restored")
		file(child, "use.mask", "-restored\nboth")
		file(child, "use.force", "both\nforced")
		defaults := "cat/pkg -ordinary"
		if row.name == "disabled" {
			defaults += " -base"
		}
		file(child, "package.use", defaults)
		file(child, "use.stable", "-drop")
		file(child, "package.use.stable", "cat/pkg -stable leaf")
		file(child, "package.use.mask", "cat/pkg order\ncat/pkg -order\n=cat/pkg-2 order")
		file(child, "package.use.stable.mask", "cat/pkg order")
		want := "reject"
		if row.mode != "reject" {
			stable := row.mode != "testing"
			flags := []string{"forced", "restored"}
			if row.name != "disabled" {
				flags = append(flags, "base")
			}
			if !stable {
				flags = append(flags, "order")
			}
			if stable && row.mode != "legacy" {
				flags = append(flags, "parent")
			}
			if stable && (row.mode == "modern" || row.name == "system" && api == "9") {
				flags = append(flags, "global")
			}
			if stable && api == "9" {
				flags = append(flags, "leaf")
			} else {
				flags = append(flags, "drop", "stable")
			}
			slices.Sort(flags)
			system := "cat/base,cat/leaf"
			if row.name == "system" {
				system += ",cat/gone"
			}
			want = fmt.Sprintf("system=%s stable=%t use=%s", system, stable, strings.Join(flags, ","))
		}
		cases = append(cases, TreeCase{row.name, row.ref, args, want})
	}
	return append(cases, removals...)
}

// Use a parent and child of the requested EAPI. The system fixture supplies
// the paths and packages only. An entire line removal differs from -flag.
func removalCases(api string, seed []string, base, child string) []TreeCase {
	var cases []TreeCase
	add := func(name, file, parent, leaf, want string) {
		args := slices.Clone(seed)
		args[0] = name
		args = append(args, "file:"+base+file+":"+parent+"\n", "file:"+child+file+":"+leaf+"\n")
		cases = append(cases, TreeCase{name, "5.2.5", args,
			"system=cat/base,cat/leaf,cat/gone stable=true use=" + want})
	}
	const initial = "base,drop,order,ordinary,restored,stable"
	const enabled = "base,drop,global,order,ordinary,restored,stable"
	add("remove-line", "package.use", "cat/pkg global\ncat/pkg global", "-cat/pkg global", initial)
	add("remove-readd", "package.use", "cat/pkg global", "-cat/pkg global\ncat/pkg global", enabled)
	add("remove-distinct", "package.use", "cat/pkg global\ncat/pkg -ordinary", "-cat/pkg -ordinary", enabled)
	add("remove-mask", "package.use.mask", "cat/pkg base", "-cat/pkg base", initial)
	add("remove-force", "package.use.force", "cat/pkg global", "-cat/pkg global", initial)
	add("remove-stable-mask", "package.use.stable.mask", "cat/pkg base", "-cat/pkg base", initial)
	add("remove-stable-force", "package.use.stable.force", "cat/pkg global", "-cat/pkg global", initial)
	if api == "9" {
		add("remove-stable", "package.use.stable", "cat/pkg global", "-cat/pkg global", initial)
	}
	return cases
}

// MatchPolicy prevents supplied JSON from naming arbitrary files.
func MatchPolicy(api string, args []string) (TreeCase, bool) {
	for _, tc := range PolicyCases(api) {
		if slices.Equal(tc.Args, args) {
			return tc, true
		}
	}
	return TreeCase{}, false
}

// MakePolicy creates a private fixture. The caller removes the returned root.
func MakePolicy(api string, args []string) (string, error) {
	tc, ok := MatchPolicy(api, args)
	if !ok {
		return "", fmt.Errorf("unknown profile policy fixture")
	}
	root, err := makeFixture(tc.Args[3:])
	if err != nil {
		return "", err
	}
	repos := fmt.Sprintf("[DEFAULT]\nmain-repo = gentoo\n[gentoo]\nlocation = %s/gentoo\n[base]\nlocation = %s/base\n", root, root)
	if err := os.WriteFile(filepath.Join(root, "etc/portage/repos.conf"), []byte(repos), 0600); err != nil {
		os.RemoveAll(root)
		return "", err
	}
	return root, nil
}
