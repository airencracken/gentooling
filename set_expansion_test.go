package gentooling_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/airencracken/gentooling"
)

func TestSharedSetSnapshot(t *testing.T) {
	calls := map[string]int{}
	sets := map[string][]string{
		"@world":  {"@left", "@right", "cat/first"},
		"@left":   {"cat/first", "@common"},
		"@right":  {"@common", "cat/last"},
		"@common": {"cat/shared:2"},
	}
	s := gentooling.NewSetExpander(func(name string) ([]string, error) {
		calls[name]++
		return sets[name], nil
	})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := s.Expand("@world")
			if err != nil || !slices.Equal(got, []string{"cat/first", "cat/shared:2", "cat/last"}) {
				t.Errorf("world: %v, %v", got, err)
				return
			}
			got[0] = "cat/other"
		}()
	}
	wg.Wait()
	for name := range sets {
		if calls[name] != 1 {
			t.Errorf("%s loaded %d times", name, calls[name])
		}
	}
}

func TestExpansionErrors(t *testing.T) {
	missing := errors.New("no such set")
	s := gentooling.NewSetExpander(func(name string) ([]string, error) {
		switch name {
		case "@a":
			return []string{"@b"}, nil
		case "@b":
			return []string{"@a"}, nil
		case "@partial":
			return []string{"cat/pkg", "@missing"}, nil
		default:
			return nil, missing
		}
	})
	for _, bad := range []string{"@", "@../x", "@-etc", "world", "@x/y"} {
		if _, err := s.Expand(bad); !errors.Is(err, gentooling.ErrInvalidData) {
			t.Errorf("invalid %q reached loader: %v", bad, err)
		}
	}
	if _, err := s.Expand("@a"); !errors.Is(err, gentooling.ErrInvalidData) || !strings.Contains(err.Error(), "@a -> @b -> @a") {
		t.Fatalf("cycle: %v", err)
	}
	if got, err := s.Expand("@partial"); !errors.Is(err, missing) || got != nil {
		t.Fatalf("partial expansion: %v, %v", got, err)
	}
}

func TestExpansionDepthIncludesCachedChildren(t *testing.T) {
	sets := map[string][]string{}
	for i := 0; i < 64; i++ {
		sets[fmt.Sprintf("@%d", i)] = []string{fmt.Sprintf("@%d", i+1)}
	}
	s := gentooling.NewSetExpander(func(name string) ([]string, error) { return sets[name], nil })
	if got, err := s.Expand("@1"); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("64 levels ending in an empty set: %v, %v", got, err)
	}
	if _, err := s.Expand("@0"); !errors.Is(err, gentooling.ErrInvalidData) {
		t.Fatalf("65 levels: %v", err)
	}
}
