package nancygx

import "testing"

func TestPipelineMoves(t *testing.T) {
	f := AfterHandler(func(*Context) error { return nil })
	p := Pipeline[AfterHandler]{}.Add("a", f).Add("b", f).Add("c", f)
	q := p.InsertAfter("c", "a", f)
	if q.items[2].name != "a" || p.items[0].name != "a" {
		t.Fatal("move/snapshot")
	}
	q = q.InsertBefore("a", "a", f)
	if q.items[0].name != "a" {
		t.Fatal("self anchor")
	}
}
