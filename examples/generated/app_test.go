package main

import (
	"github.com/kunjee17/nancygx/internal/exampletest"
	"testing"
)

func TestGreetingsContract(t *testing.T) { exampletest.Greetings(t, application) }

func TestNilGeneratedReceiverFailsAtConstruction(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("nil receiver must fail before serving")
		}
	}()
	var greetings *Greetings
	greetings.Module()
}
