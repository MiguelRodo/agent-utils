package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MiguelRodo/agent-utils"
)

func TestSelectAndDiagnose(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("OPENAI_API_KEY_PRO", "")
	t.Setenv("PATH", home)
	if err := os.WriteFile(filepath.Join(home, "copilot"), []byte("#!/bin/sh\nexit 42\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"select", "openai", "--suffix", "pro"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"doctor"}); err == nil {
		t.Fatal("missing selected key")
	}
	t.Setenv("OPENAI_API_KEY_PRO", "fake")
	if err := run([]string{"doctor"}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"select", "github", "--model", "example"}, {"select", "openai", "--suffix", "../bad"}, {"select", "openai", "--effort", "wrong"}, {"select", "openai", "--suffix", "_"}} {
		if err := run(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if copilot.Current(home) != "openai" {
		t.Fatal("invalid selection replaced previous provider")
	}
	if _, err := os.Stat(filepath.Join(home, ".bashrc")); !os.IsNotExist(err) {
		t.Fatal("modified shell startup")
	}
}
