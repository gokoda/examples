// Command search runs the search service; see package github.com/gokoda/examples/search.
package main

import (
	"os"

	"github.com/gokoda/examples/search"
)

func main() {
	if err := search.Main(); err != nil {
		os.Exit(1) // the app has logged the error
	}
}
