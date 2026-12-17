// Command pmshandoff exports alternating manager fixtures as JSON Lines.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/airencracken/gentooling/pmscheck"
)

func main() {
	pkgcore := flag.Bool("pkgcore", false, "alternate Arise with pkgcore instead of Portage")
	flag.Parse()
	cases := pmscheck.HandoffCases()
	if *pkgcore {
		cases = pmscheck.PkgcoreHandoffCases()
	}
	enc := json.NewEncoder(os.Stdout)
	for _, tc := range cases {
		if err := enc.Encode(tc); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
