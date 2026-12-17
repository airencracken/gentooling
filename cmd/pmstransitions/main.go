// Command pmstransitions exports package identity and root transition fixtures as JSON Lines.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/airencracken/gentooling/pmscheck"
)

func main() {
	enc := json.NewEncoder(os.Stdout)
	for _, tc := range pmscheck.TransitionCases() {
		if err := enc.Encode(tc); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
