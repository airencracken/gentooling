// Command pmstables checks implementation observations against a selected PMS table TSV.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/airencracken/gentooling/pmscheck"
)

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: pmstables cells.tsv < observations.jsonl")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		return err
	}
	defer f.Close()
	v, err := pmscheck.ReadTableValues(f)
	if err != nil {
		return err
	}
	d := json.NewDecoder(os.Stdin)
	d.DisallowUnknownFields()
	rows := make([]pmscheck.Observation, 0, len(v))
	for {
		var o pmscheck.Observation
		err := d.Decode(&o)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if len(rows) >= len(v) {
			return fmt.Errorf("too many observations")
		}
		rows = append(rows, o)
	}
	if err := v.Verify(rows); err != nil {
		return err
	}
	fmt.Printf("Matched %d selected PMS values.\n", len(rows))
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
