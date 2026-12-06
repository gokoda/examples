// Command bank runs the bank service; see package github.com/gokoda/examples/bank.
package main

import (
	"os"

	"github.com/gokoda/examples/bank"
)

func main() {
	if err := bank.Main(); err != nil {
		os.Exit(1) // the app has logged the error
	}
}
