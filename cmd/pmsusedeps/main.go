// Command pmsusedeps exports portable USE dependency inputs without executing an ebuild.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/airencracken/gentooling/pmscheck"
)

func main() {
	enc := json.NewEncoder(os.Stdout)
	for _, api := range []string{"7", "8", "9"} {
		for _, tc := range pmscheck.UseDependencyCases(api) {
			if err := enc.Encode(tc); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
	}
}
