//go:build tui

package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/airencracken/gentooling/snapshots"
	"github.com/airencracken/gentooling/stage"
)

func TestReviewScreens(t *testing.T) {
	s := screen{width: 90, height: 12, report: report{Archive: "sample", Blocked: true}}
	s.report.Inventory.Findings = []stage.Finding{{Code: "test", Severity: "block", Advice: "Stop here"}}
	for _, want := range []string{"Overview", "Archive", "Storage", "Actions"} {
		if got := s.View().Content; !strings.Contains(got, "["+want+"]") {
			t.Fatal(got)
		}
		s.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	s.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if !strings.Contains(s.View().Content, "Stop here") {
		t.Fatal(s.View().Content)
	}
	s.Update(tea.WindowSizeMsg{Width: 1, Height: 1})
	s.View()
}

func TestStorageScreenShowsClone(t *testing.T) {
	inv, err := readReport("zfs", "../../snapshots/testdata/zfs.txt")
	if err != nil {
		t.Fatal(err)
	}
	s := screen{width: 110, height: 22, report: report{Storage: []snapshots.Inventory{inv}}}
	for range 2 {
		s.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	}
	if got := s.View().Content; !strings.Contains(got, `filesystem clone  "tank/test"  from "tank/root@before"`) {
		t.Fatal(got)
	}
}
