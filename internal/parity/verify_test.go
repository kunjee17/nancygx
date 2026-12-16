package parity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func manifest(t *testing.T) Manifest {
	t.Helper()
	b, e := os.ReadFile("../../docs/reference/nancy-v2.json")
	if e != nil {
		t.Fatal(e)
	}
	var m Manifest
	if e = json.Unmarshal(b, &m); e != nil {
		t.Fatal(e)
	}
	return m
}
func TestInventory(t *testing.T) {
	if e := Verify(manifest(t), "../..", ""); e != nil {
		t.Fatal(e)
	}
}
func TestRejectMutations(t *testing.T) {
	cases := map[string]func(*Manifest){
		"missing package": func(m *Manifest) { m.Projects = m.Projects[1:] },
		"invalid local link": func(m *Manifest) {
			m.Features[0].Status = "implemented"
			m.Features[0].Target = Target{"missing_test.go", "TestMissing"}
		},
		"duplicate ID":     func(m *Manifest) { m.Features[1].ID = m.Features[0].ID },
		"unowned behavior": func(m *Manifest) { m.Features[0].Owner = "" },
		"wrong SHA":        func(m *Manifest) { m.Reference.SHA = "wrong" },
		"invalid implemented target": func(m *Manifest) {
			m.Features[0].Status = "implemented"
			m.Features[0].Target = Target{"hello_world_test.go", "TestInvented"}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			m := manifest(t)
			mutate(&m)
			if e := Verify(m, "../..", ""); e == nil {
				t.Fatal("accepted invalid manifest")
			}
		})
	}
}
func TestExecutableTarget(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sample_test.go")
	os.WriteFile(file, []byte("package sample\nfunc TestFake() {}\n"), 0600)
	if validTarget(dir, Target{"sample_test.go", "TestFake"}) == nil {
		t.Fatal("accepted non-test signature")
	}
}

func TestDiscoveryIdentity(t *testing.T) {
	cases := []struct {
		name, source string
		valid        bool
	}{
		{"Testhelper", "import \"testing\"\nfunc Testhelper(t *testing.T) {}", false},
		{"TestGeneric", "import \"testing\"\nfunc TestGeneric[P any](t *testing.T) {}", false},
		{"TestFake", "import testing \"example.org/fake\"\nfunc TestFake(t *testing.T) {}", false},
		{"TestAbsent", "func TestAbsent(t *testing.T) {}", false},
		{"TestAlias", "import tt \"testing\"\nfunc TestAlias(t *tt.T) {}", true},
		{"TestÉ", "import \"testing\"\nfunc TestÉ(t *testing.T) {}", true},
		{"Testé", "import \"testing\"\nfunc Testé(t *testing.T) {}", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "identity_test.go"), []byte("package fixture\n"+c.source), 0600); err != nil {
				t.Fatal(err)
			}
			err := validTarget(dir, Target{"identity_test.go", c.name})
			if (err == nil) != c.valid {
				t.Fatalf("validTarget error=%v; want valid=%v", err, c.valid)
			}
		})
	}
}
