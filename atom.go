package gentooling

import (
	"fmt"
	"strconv"
	"strings"
)

// Op is a Gentoo package atom version operator.
type Op string

const (
	OpNone   Op = ""
	OpLess   Op = "<"
	OpLessEq Op = "<="
	OpEq     Op = "="
	OpEqGlob Op = "=*"
	OpTilde  Op = "~"
	OpGtEq   Op = ">="
	OpGt     Op = ">"
)

// SlotOp describes the rebuild semantics attached to an atom slot.
type SlotOp string

const (
	SlotOpNone SlotOp = ""
	SlotOpEq   SlotOp = "="
	SlotOpStar SlotOp = "*"
)

// Version is a parsed Gentoo package version.
type Version struct {
	Raw      string
	Revision int // Saturates at the largest int. RevisionText preserves all digits.
}

// UseDependency is one USE constraint attached to an atom.
type UseFlag struct {
	Name        string
	Enabled     bool
	Conditional bool
	Equal       bool
	Negated     bool
	Default     *bool
}

// Atom is a parsed Gentoo package dependency atom.
type Atom struct {
	Op       Op
	Category string
	Package  string
	Version  *Version
	Slot     string
	Subslot  string
	SlotOp   SlotOp
	Repo     string
	UseFlags []UseFlag
}

// UseState contains both enabled and declared USE state. Caller is used to
// evaluate conditional and equality dependencies.
type UseState struct {
	Enabled  map[string]bool
	Declared map[string]bool
	Caller   map[string]bool
}

type atomContext uint8

const (
	queryAtom atomContext = iota
	sourceAtom
	allowCPV
)

// ParseAtom parses a package query, including repository qualifiers and
// recorded slot bindings. A version requires an operator.
func ParseAtom(raw string) (Atom, error) {
	return parseAtom(raw, queryAtom)
}

// ParseSourceAtom parses a single unblocked dependency atom as written by
// an EAPI 7, 8 or 9 ebuild. The caller validates the surrounding expression
// (including PDEPEND and any-of restrictions) and the owner's IUSE_EFFECTIVE.
func ParseSourceAtom(raw string) (Atom, error) {
	a, err := parseAtom(raw, sourceAtom)
	if err != nil {
		return Atom{}, err
	}
	if a.Repo != "" || a.SlotOp == SlotOpEq && a.Subslot != "" {
		return Atom{}, fmt.Errorf("%w: repository or recorded binding in source atom %q", ErrInvalidData, raw)
	}
	return a, nil
}

// ParsePackageAtom is the pointer-returning compatibility form of ParseAtom.
func ParsePackageAtom(raw string) (*Atom, error) {
	parsed, err := ParseAtom(raw)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

// Parse accepts either a package atom or a bare CPV identity.
func Parse(raw string) (*Atom, error) {
	parsed, err := parseAtom(raw, allowCPV)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

// ParsePackageVersion parses a CPV. Unlike ParseAtom, it accepts a version
// without a dependency operator.
func ParsePackageVersion(raw string) (Atom, error) {
	return parseAtom(raw, allowCPV)
}

// ParseVersion parses a Gentoo version.
func ParseVersion(raw string) (*Version, error) {
	if !validVersion(raw) {
		return nil, fmt.Errorf("%w: version %q", ErrInvalidData, raw)
	}
	revision := 0
	if index := strings.LastIndex(raw, "-r"); index >= 0 {
		// Syntax was checked above, so the only possible error is range.
		parsed, _ := strconv.ParseInt(raw[index+2:], 10, strconv.IntSize)
		revision = int(parsed)
	}
	return &Version{Raw: raw, Revision: revision}, nil
}

func parseAtom(raw string, context atomContext) (Atom, error) {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return Atom{}, fmt.Errorf("%w: atom %q", ErrInvalidData, raw)
	}
	for index := range len(raw) {
		if raw[index] < 0x21 || raw[index] > 0x7e {
			return Atom{}, fmt.Errorf("%w: atom %q contains invalid byte", ErrInvalidData, raw)
		}
	}
	result := Atom{}
	for _, candidate := range []struct {
		text string
		op   Op
	}{{"<=", OpLessEq}, {">=", OpGtEq}, {"<", OpLess}, {">", OpGt}, {"~", OpTilde}, {"=", OpEq}} {
		if strings.HasPrefix(raw, candidate.text) {
			result.Op, raw = candidate.op, raw[len(candidate.text):]
			break
		}
	}
	if strings.HasPrefix(raw, "!") {
		return Atom{}, fmt.Errorf("%w: blocker is a dependency expression, not an atom", ErrInvalidData)
	}
	if open := strings.IndexByte(raw, '['); open >= 0 {
		if !strings.HasSuffix(raw, "]") {
			return Atom{}, fmt.Errorf("%w: unterminated USE dependency", ErrInvalidData)
		}
		parsed, err := parseUseDependencies(raw[open+1:len(raw)-1], context)
		if err != nil {
			return Atom{}, err
		}
		result.UseFlags, raw = parsed, raw[:open]
	}
	if repoAt := strings.Index(raw, "::"); repoAt >= 0 {
		result.Repo, raw = raw[repoAt+2:], raw[:repoAt]
		if !ValidRepositoryName(result.Repo) || strings.Contains(raw, "::") {
			return Atom{}, fmt.Errorf("%w: repository in atom", ErrInvalidData)
		}
	}
	if slotAt := strings.IndexByte(raw, ':'); slotAt >= 0 {
		slot := raw[slotAt+1:]
		raw = raw[:slotAt]
		switch slot {
		case "=":
			result.SlotOp = SlotOpEq
		case "*":
			result.SlotOp = SlotOpStar
		default:
			if strings.HasSuffix(slot, "=") {
				result.SlotOp = SlotOpEq
				slot = strings.TrimSuffix(slot, "=")
			}
			if strings.Contains(slot, "*") {
				return Atom{}, fmt.Errorf("%w: invalid slot operator", ErrInvalidData)
			}
			var subslot bool
			result.Slot, result.Subslot, subslot = strings.Cut(slot, "/")
			if !ValidSlotName(result.Slot) ||
				(subslot && !ValidSlotName(result.Subslot)) {
				return Atom{}, fmt.Errorf("%w: slot in atom", ErrInvalidData)
			}
		}
	}
	category, packageVersion, found := strings.Cut(raw, "/")
	if !found || !ValidCategoryName(category) {
		return Atom{}, fmt.Errorf("%w: category in atom", ErrInvalidData)
	}
	result.Category = category
	pf, glob := strings.CutSuffix(packageVersion, "*")
	name, version := splitVersion(pf)
	if !ValidPackageName(name) {
		return Atom{}, fmt.Errorf("%w: package in atom", ErrInvalidData)
	}
	result.Package = name
	if glob {
		if result.Op != OpEq || version == "" {
			return Atom{}, fmt.Errorf("%w: wildcard requires = and a version", ErrInvalidData)
		}
		result.Op = OpEqGlob
	}
	if version != "" {
		var err error
		result.Version, err = ParseVersion(version)
		if err != nil {
			return Atom{}, err
		}
	}
	if result.Op != OpNone && result.Version == nil {
		return Atom{}, fmt.Errorf("%w: atom operator requires a version", ErrInvalidData)
	}
	if result.Version != nil && result.Op == OpNone && context != allowCPV {
		return Atom{}, fmt.Errorf("%w: versioned package atom requires an operator", ErrInvalidData)
	}
	return result, nil
}

func parseUseDependencies(raw string, context atomContext) ([]UseFlag, error) {
	if raw == "" {
		return nil, fmt.Errorf("%w: empty USE dependency", ErrInvalidData)
	}
	seen := make(map[string]bool)
	defaults := make(map[string]*bool)
	result := make([]UseFlag, 0)
	for _, original := range strings.Split(raw, ",") {
		if original == "" {
			return nil, fmt.Errorf("%w: empty USE dependency", ErrInvalidData)
		}
		token := original
		item := UseFlag{Enabled: true}
		if strings.HasPrefix(token, "!") {
			item.Negated, token = true, token[1:]
		} else if strings.HasPrefix(token, "-") {
			item.Enabled, token = false, token[1:]
		}
		if strings.HasSuffix(token, "?") {
			item.Conditional, token = true, strings.TrimSuffix(token, "?")
		} else if strings.HasSuffix(token, "=") {
			item.Equal, token = true, strings.TrimSuffix(token, "=")
		}
		if strings.HasSuffix(token, "(+)") || strings.HasSuffix(token, "(-)") {
			value := strings.HasSuffix(token, "(+)")
			item.Default = &value
			token = token[:len(token)-3]
		}
		if token == "" || !ValidUseName(token) || seen[original] ||
			item.Negated && !item.Conditional && !item.Equal ||
			!item.Enabled && (item.Conditional || item.Equal) {
			return nil, fmt.Errorf("%w: USE dependency %q", ErrInvalidData, original)
		}
		// In source, every requirement participates in the conjunction,
		// including repetitions. Keep the query API's duplicate check.
		if context != sourceAtom {
			seen[original] = true
		}
		if prev, found := defaults[token]; found && prev != item.Default &&
			(prev == nil || item.Default == nil || *prev != *item.Default) {
			return nil, fmt.Errorf("%w: inconsistent USE defaults for %q", ErrInvalidData, token)
		}
		defaults[token], item.Name = item.Default, token
		result = append(result, item)
	}
	return result, nil
}

// Compare returns -1, 0, or 1 using Gentoo package version ordering.
func (version *Version) Compare(other *Version) int {
	if version == nil && other == nil {
		return 0
	}
	if version == nil {
		return -1
	}
	if other == nil {
		return 1
	}
	if order := compareBase(version, other, false); order != 0 {
		return order
	}
	return compareNumeric(version.RevisionText(), other.RevisionText())
}

// EffectiveSubslot returns the implicit subslot when SLOT omits one.
func (p PackageID) EffectiveSubslot() string {
	if p.Subslot == "" {
		return p.Slot
	}
	return p.Subslot
}

// Matches reports whether a package and its USE state satisfy the atom.
func (atom Atom) Matches(packageID PackageID, use UseState) (bool, error) {
	if atom.Category == "" || atom.Package == "" {
		return false, fmt.Errorf("%w: uninitialized atom", ErrInvalidData)
	}
	if atom.Category != packageID.Category || atom.Package != packageID.Name ||
		atom.Repo != "" && atom.Repo != packageID.Repository ||
		atom.Slot != "" && atom.Slot != packageID.Slot ||
		atom.Subslot != "" && atom.Subslot != packageID.EffectiveSubslot() {
		return false, nil
	}
	if atom.Version != nil {
		candidate, err := ParseVersion(packageID.Version)
		if err != nil {
			return false, err
		}
		comparison := candidate.Compare(atom.Version)
		matched := false
		switch atom.Op {
		case OpEq:
			matched = comparison == 0
		case OpLess:
			matched = comparison < 0
		case OpLessEq:
			matched = comparison <= 0
		case OpGt:
			matched = comparison > 0
		case OpGtEq:
			matched = comparison >= 0
		case OpTilde:
			matched = compareBase(candidate, atom.Version, false) == 0
		case OpEqGlob:
			matched = comparison == 0 || (!strings.Contains(atom.Version.Raw, "-r") && compareBase(candidate, atom.Version, true) == 0)
		default:
			return false, fmt.Errorf("%w: version without operator", ErrInvalidData)
		}
		if !matched {
			return false, nil
		}
	}
	for _, dependency := range atom.UseFlags {
		required := dependency.Enabled
		caller := use.Caller[dependency.Name]
		switch {
		case dependency.Conditional:
			if caller == dependency.Negated {
				continue
			}
			// !x? fires when the caller has x disabled and then
			// requires x disabled on the provider too.
			required = caller
		case dependency.Equal:
			required = caller != dependency.Negated
		}
		target := use.Enabled[dependency.Name]
		if !use.Declared[dependency.Name] {
			if dependency.Default == nil {
				return false, nil
			}
			target = *dependency.Default
		}
		if target != required {
			return false, nil
		}
	}
	return true, nil
}

func (atom Atom) String() string {
	var result strings.Builder
	if atom.Op == OpEqGlob {
		result.WriteByte('=')
	} else {
		result.WriteString(string(atom.Op))
	}
	result.WriteString(atom.Category)
	result.WriteByte('/')
	result.WriteString(atom.Package)
	if atom.Version != nil {
		result.WriteByte('-')
		result.WriteString(atom.Version.Raw)
		if atom.Op == OpEqGlob {
			result.WriteByte('*')
		}
	}
	if atom.Slot != "" || atom.SlotOp != SlotOpNone {
		result.WriteByte(':')
		result.WriteString(atom.Slot)
		if atom.Subslot != "" {
			result.WriteByte('/')
			result.WriteString(atom.Subslot)
		}
		result.WriteString(string(atom.SlotOp))
	}
	if atom.Repo != "" {
		result.WriteString("::")
		result.WriteString(atom.Repo)
	}
	if len(atom.UseFlags) > 0 {
		result.WriteByte('[')
		for index, dependency := range atom.UseFlags {
			if index > 0 {
				result.WriteByte(',')
			}
			if dependency.Negated {
				result.WriteByte('!')
			} else if !dependency.Enabled {
				result.WriteByte('-')
			}
			result.WriteString(dependency.Name)
			if dependency.Default != nil {
				if *dependency.Default {
					result.WriteString("(+)")
				} else {
					result.WriteString("(-)")
				}
			}
			if dependency.Conditional {
				result.WriteByte('?')
			} else if dependency.Equal {
				result.WriteByte('=')
			}
		}
		result.WriteByte(']')
	}
	return result.String()
}
