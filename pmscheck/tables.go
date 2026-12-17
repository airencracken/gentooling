package pmscheck

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// Cell identifies one selected value. Row is "EAPI" for feature panels.
// Use the exact heading and table number from the applicable edition.
type Cell struct {
	EAPI   string `json:"eapi"`
	Table  string `json:"table"`
	Row    string `json:"row"`
	Column string `json:"column"`
}

// Observation is a comparison result from an implementation-specific probe.
// A permission is not a requirement to exercise the opposite behavior.
// An inactive row belongs to a variable removed in this EAPI.
type Observation struct {
	Cell
	Value string `json:"value"`
	Kind  string `json:"kind"`
}

type TableValues map[Cell]string

// ReadTableValues loads the selected table TSV. The final evidence column is
// specific to the caller and does not take part in comparisons.
func ReadTableValues(src io.Reader) (TableValues, error) {
	r := csv.NewReader(src)
	r.Comma = '\t'
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	if strings.Join(header, "\t") != "EAPI\tTable\tRow\tColumn\tValue\tEvidence" || len(header) != 6 {
		return nil, fmt.Errorf("invalid PMS table header")
	}
	values := TableValues{}
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		key := Cell{row[0], row[1], row[2], row[3]}
		if key.EAPI == "" || key.Table == "" || key.Row == "" || key.Column == "" || row[4] == "" || values[key] != "" {
			return nil, fmt.Errorf("empty or duplicate PMS cell %+v", key)
		}
		values[key] = row[4]
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("no PMS table values")
	}
	return values, nil
}

// Check compares one observation. Verify additionally requires full coverage.
func (v TableValues) Check(o Observation) error {
	switch o.Kind {
	case "observed", "permission", "inactive":
	default:
		return fmt.Errorf("invalid observation kind %q", o.Kind)
	}
	want, ok := v[o.Cell]
	if !ok {
		return fmt.Errorf("unknown PMS cell %+v", o.Cell)
	}
	if o.Value != want {
		return fmt.Errorf("PMS %+v: got %q, want %q", o.Cell, o.Value, want)
	}
	return nil
}

func (v TableValues) Verify(rows []Observation) error {
	seen := map[Cell]bool{}
	for _, o := range rows {
		if err := v.Check(o); err != nil {
			return err
		}
		if seen[o.Cell] {
			return fmt.Errorf("duplicate observation %+v", o.Cell)
		}
		seen[o.Cell] = true
	}
	if len(seen) != len(v) {
		return fmt.Errorf("missing %d PMS observations", len(v)-len(seen))
	}
	return nil
}
