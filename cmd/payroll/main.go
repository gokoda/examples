// Command payroll runs the payroll service; see package github.com/gokoda/examples/payroll.
package main

import (
	"os"

	"github.com/gokoda/examples/payroll"
)

func main() {
	if err := payroll.Main(); err != nil {
		os.Exit(1) // the app has logged the error
	}
}
