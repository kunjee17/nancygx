package main

import (
	"testing"

	"github.com/kunjee17/nancygx/internal/exampletest"
)

func TestGreetingsContract(t *testing.T) { exampletest.Greetings(t, application) }
