// Command nancygen generates optional Nancy module registrations from Go comments.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kunjee17/nancygx/internal/nancygen"
)

func main() {
	if err := run(os.Args[1:], os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "nancygen:", err)
		os.Exit(1)
	}
}

func run(args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("nancygen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", ".", "directory containing one annotated Go package")
	name := flags.String("output", "zz_nancy.gen.go", "generated .go filename within that directory")
	check := flags.Bool("check", false, "report missing/stale output without changing files")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if filepath.Base(*name) != *name || strings.ContainsAny(*name, "/\\") || !strings.HasSuffix(*name, ".go") || strings.HasSuffix(*name, "_test.go") || strings.HasPrefix(*name, ".") || strings.HasPrefix(*name, "_") {
		return fmt.Errorf("output must be an ordinary non-test .go filename")
	}
	path := filepath.Join(*dir, *name)
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && !bytes.HasPrefix(existing, []byte(nancygen.Header)) {
		return fmt.Errorf("refusing to overwrite non-nancygen file %s", path)
	}
	generated, err := nancygen.Generate(*dir)
	if err != nil {
		return err
	}
	if *check {
		if !bytes.Equal(existing, generated) {
			return fmt.Errorf("%s is missing or stale; run go generate", path)
		}
		return nil
	}
	if bytes.Equal(existing, generated) {
		return nil
	}
	file, err := os.CreateTemp(*dir, ".nancygen-*.go")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(generated); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(0644); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
