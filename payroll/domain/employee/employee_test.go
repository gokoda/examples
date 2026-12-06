package employee

import (
	"strings"
	"testing"

	"github.com/gokoda/core/errs"
	"github.com/gokoda/core/money"

	"github.com/gokoda/examples/payroll/events"
)

func TestHire(t *testing.T) {
	e, err := Hire(Spec{Name: " Ada ", Email: "ADA@example.com", Salary: money.New(1_000_00, "SLE"), BankAccount: "ACC-1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(e.ID(), "emp_") || e.Name() != "Ada" || e.Email() != "ada@example.com" || e.Salary() != money.New(1_000_00, "SLE") || !e.IsNew() {
		t.Errorf("employee = %s %q %q %v", e.ID(), e.Name(), e.Email(), e.Salary())
	}
	evs := e.PullEvents()
	if len(evs) != 1 || evs[0].Event.(events.EmployeeHired).EmployeeID != e.ID() {
		t.Errorf("events = %+v", evs)
	}
	_, err = Hire(Spec{Name: " ", Email: "nope", Salary: money.New(0, "SLE")})
	if !errs.Is(err, errs.KindInvalid) {
		t.Fatalf("err = %v", err)
	}
	for _, field := range []string{"name", "email", "salary", "bank_account"} {
		if !strings.Contains(errs.Message(err), field) {
			t.Errorf("violations %q miss %s", errs.Message(err), field)
		}
	}
}
