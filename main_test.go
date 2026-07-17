package main

import (
	"os"
	"testing"
)

func TestRun(t *testing.T) {
	if code := run([]string{"sao", "--help"}); code != 0 {
		t.Fatalf("expected exit 0 for --help, got %d", code)
	}
	if code := run([]string{"sao", "--definitely-not-a-flag"}); code != 1 {
		t.Fatalf("expected exit 1 for bad flag, got %d", code)
	}
}

func TestMainFunc(t *testing.T) {
	oldExit := osExit
	oldArgs := os.Args
	t.Cleanup(func() {
		osExit = oldExit
		os.Args = oldArgs
	})

	var gotCode = -1
	osExit = func(code int) { gotCode = code }
	os.Args = []string{"sao", "--help"}

	main()
	if gotCode != 0 {
		t.Fatalf("expected exit code 0, got %d", gotCode)
	}
}
