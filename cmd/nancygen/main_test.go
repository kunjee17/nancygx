package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const source = `package demo
//nancy:module /
type Home struct{}
//nancy:get /
func(h *Home) Hello() string {return "Hello"}
`

func TestCLIProducesCheckedOutputAndRefusesStaleFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "home.go")
	if err := os.WriteFile(path, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	args := []string{"-dir", dir}
	if err := run(append(args, "-check"), &stderr); err == nil {
		t.Fatal("missing output passed check")
	}
	if err := run(args, &stderr); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "zz_nancy.gen.go")
	first, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(append(args, "-check"), &stderr); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(source, "nancy:get /", "nancy:get /new", 1)), 0644); err != nil {
		t.Fatal(err)
	}
	if err := run(append(args, "-check"), &stderr); err == nil {
		t.Fatal("stale output passed check")
	}
	after, _ := os.ReadFile(output)
	if !bytes.Equal(first, after) {
		t.Fatal("check mutated output")
	}
	if err := os.WriteFile(path, []byte(strings.Replace(source, "nancy:get /", "nancy:get /{bad", 1)), 0644); err != nil {
		t.Fatal(err)
	}
	if err := run(args, &stderr); err == nil {
		t.Fatal("invalid route generated output")
	}
	after, _ = os.ReadFile(output)
	if !bytes.Equal(first, after) {
		t.Fatal("failed generation replaced existing output")
	}
}

func TestCLIProtectsUserFilesAndRejectsInvalidArguments(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "home.go"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "zz_nancy.gen.go")
	if err := os.WriteFile(output, []byte("package demo\n// user-owned\n"), 0644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if err := run([]string{"-dir", dir}, &stderr); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("got %v", err)
	}
	for _, args := range [][]string{{"-unknown"}, {"extra"}, {"-output", "../outside.go"}, {"-output", "x_test.go"}, {"-output", "_hidden.go"}, {"-output", "file.txt"}} {
		if err := run(args, &stderr); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
