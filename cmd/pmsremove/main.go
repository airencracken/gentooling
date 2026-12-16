// Command pmsremove exports standalone removal fixtures as JSON Lines.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/airencracken/gentooling/pmscheck"
)

func main() {
	enc := json.NewEncoder(os.Stdout)
	for _, tc := range pmscheck.RemovalToolCases() {
		if err := enc.Encode(tc); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
