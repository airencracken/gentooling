package mergehistory_test

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/airencracken/gentooling/mergehistory"
)

func completed(cpv string, duration int64) mergehistory.Event {
	return mergehistory.Event{Package: "sys-process/htop", CPV: cpv, Kind: "merge", Status: "completed", DurationSeconds: &duration}
}

func TestPackageOnlyPrediction(t *testing.T) {
	events := []mergehistory.Event{
		completed("sys-process/htop-3.5.1", 14),
		completed("sys-process/htop-3.5.1", 17),
		completed("", 20),
	}
	got, ok := mergehistory.Predict(events, "sys-process/htop", "", "", "")
	if !ok || got.Samples != 3 || got.Seconds != 17 || got.Basis != "same package" {
		t.Fatalf("package estimate: %+v", got)
	}
}

func TestSaturatedTotalKeepsMean(t *testing.T) {
	event := completed("sys-process/htop-3.5.1", math.MaxInt64)
	got := mergehistory.Summarize([]mergehistory.Event{event, event})
	if len(got) != 1 || got[0].TotalSeconds != math.MaxInt64 || got[0].MeanSeconds != float64(math.MaxInt64) {
		t.Fatalf("overflow: %+v", got)
	}
}

func TestLiveEstimateRequiresWriter(t *testing.T) {
	proc := t.TempDir()
	for _, sub := range []string{"fd", "fdinfo"} {
		if err := os.MkdirAll(filepath.Join(proc, "123", sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/work/sys-process/htop-3.5.1/temp/build.log", filepath.Join(proc, "123/fd/5")); err != nil {
		t.Fatal(err)
	}
	start := time.Unix(100, 0)
	e := completed("sys-process/htop-3.5.1", 17)
	active := mergehistory.Event{Kind: e.Kind, Package: e.Package, CPV: e.CPV, StartedAt: &start, Status: "incomplete"}
	for _, flags := range []string{"00", "01"} {
		if err := os.WriteFile(filepath.Join(proc, "123/fdinfo/5"), []byte("flags:\t"+flags+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		jobs, limited, err := mergehistory.CurrentMerges(t.Context(), proc, []mergehistory.Event{e, active}, start.Add(7*time.Second), mergehistory.EstimateOptions{Details: true})
		if err != nil || limited {
			t.Fatalf("proc evidence: %t, %v", limited, err)
		}
		if flags == "00" {
			if len(jobs) > 0 {
				t.Fatal("reader treated as active build")
			}
		} else if len(jobs) != 1 || jobs[0].Remaining == nil || *jobs[0].Remaining != 10 || jobs[0].Details == nil {
			t.Fatalf("live estimate: %+v", jobs)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := mergehistory.CurrentMerges(ctx, proc, nil, start, mergehistory.EstimateOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
