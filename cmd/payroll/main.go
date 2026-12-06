// Command payroll runs the payroll service (see package
// github.com/gokoda/examples/payroll).
package main

import "github.com/gokoda/examples/payroll"

func main() { payroll.Service().Start() }
