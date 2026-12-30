package gentooling

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

var setReference = regexp.MustCompile(`^@[a-zA-Z0-9_+][a-zA-Z0-9_.+-]*$`)

// ValidSetReference reports whether name is a simple @name reference.
// It does not check whether the set exists.
func ValidSetReference(name string) bool { return setReference.MatchString(name) }

// SetExpander resolves nested package sets for one consistent snapshot of
// configuration and installed packages. Concurrent calls are serialized.
type SetExpander struct {
	mu    sync.Mutex
	load  func(string) ([]string, error)
	cache map[string]expandedSet
}

type expandedSet struct {
	members []string
	depth   int // includes this set, even if empty
}

// NewSetExpander takes a loader for direct members of a named set (including
// the leading @). The loader owns atom validation and must not call Expand
// on this expander. Create a fresh expander when the inputs change.
func NewSetExpander(load func(string) ([]string, error)) *SetExpander {
	return &SetExpander{load: load, cache: make(map[string]expandedSet)}
}

// Expand returns a caller-owned list of unique leaves in first-seen order.
// Cycles, invalid references and chains of more than 64 sets wrap ErrInvalidData.
func (s *SetExpander) Expand(name string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.load == nil {
		return nil, fmt.Errorf("%w: missing package set loader", ErrInvalidData)
	}
	result, err := s.visit(name, nil)
	if err != nil {
		return nil, err
	}
	return slices.Clone(result.members), nil
}

func (s *SetExpander) visit(name string, path []string) (expandedSet, error) {
	if !ValidSetReference(name) {
		return expandedSet{}, fmt.Errorf("%w: invalid package set %q", ErrInvalidData, name)
	}
	if slices.Contains(path, name) {
		return expandedSet{}, fmt.Errorf("%w: package set cycle %s", ErrInvalidData, strings.Join(append(path, name), " -> "))
	}
	// A cached subtree still counts towards the nesting limit.
	cached, ok := s.cache[name]
	if len(path)+max(1, cached.depth) > 64 {
		return expandedSet{}, fmt.Errorf("%w: package sets nested too deeply at %s", ErrInvalidData, name)
	}
	if ok {
		return cached, nil
	}
	entries, err := s.load(name)
	if err != nil {
		return expandedSet{}, fmt.Errorf("%s: %w", name, err)
	}
	result := expandedSet{members: []string{}, depth: 1}
	seen := map[string]bool{}
	for _, entry := range entries {
		items := []string{entry}
		if strings.HasPrefix(entry, "@") {
			child, err := s.visit(entry, append(path, name))
			if err != nil {
				return expandedSet{}, fmt.Errorf("%s: %w", name, err)
			}
			result.depth = max(result.depth, 1+child.depth)
			items = child.members
		}
		for _, item := range items {
			if !seen[item] {
				seen[item] = true
				result.members = append(result.members, item)
			}
		}
	}
	s.cache[name] = result
	return result, nil
}
