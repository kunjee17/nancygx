package corefixture

import (
	"context"
	n "github.com/kunjee17/nancygx"
)

// ValidationCustomer demonstrates an explicitly imported application model/rule.
type ValidationCustomer struct{ Name string }

func CustomerValidator() n.Validator[ValidationCustomer] {
	return n.Rules[ValidationCustomer]().Check("Name", "required", "name is required", func(_ context.Context, m ValidationCustomer) (bool, error) { return m.Name != "", nil })
}
