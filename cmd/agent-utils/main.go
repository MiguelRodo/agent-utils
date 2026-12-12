package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/MiguelRodo/agent-utils"
)

var version = "dev"

const usage = `Usage:
  agent-utils select github|deepseek|openai [--suffix NAME] [--model ID] [--effort LEVEL]
  agent-utils status
  agent-utils doctor
  agent-utils --version

Options apply only to OpenAI (default gpt-6.2-sol, medium).
Load the function once in Bash or Zsh with source ~/.config/setupmjr/agent/copilot.sh.
Launch with plain copilot. No credentials or startup files are changed.`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println(usage)
		return nil
	}
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println("agent-utils", version)
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "status":
		copilot.Status(home)
	case len(args) == 1 && args[0] == "doctor":
		failed := false
		if _, err := exec.LookPath("copilot"); err != nil {
			fmt.Println("FAIL: copilot missing on PATH")
			failed = true
		}
		copilot.Diagnose(home, func(level, msg string) { fmt.Printf("%s: %s\n", level, msg); failed = failed || level == "FAIL" })
		if failed {
			return errors.New("Copilot checks failed")
		}
	case len(args) >= 2 && args[0] == "select":
		var suffix, model, effort string
		f := flag.NewFlagSet("select", flag.ContinueOnError)
		f.StringVar(&suffix, "suffix", "", "named OpenAI credential")
		f.StringVar(&model, "model", "", "OpenAI model ID")
		f.StringVar(&effort, "effort", "", "low, medium, high, xhigh or max")
		f.StringVar(&effort, "reasoning-effort", "", "alias for --effort")
		if err := f.Parse(args[2:]); err != nil {
			return errors.New(usage)
		}
		suffix = strings.TrimPrefix(strings.TrimSpace(suffix), "_")
		invalid := f.NArg() != 0
		f.Visit(func(v *flag.Flag) {
			if v.Value.String() == "" || strings.HasPrefix(v.Value.String(), "-") {
				invalid = true
			}
		})
		if invalid {
			return errors.New(usage)
		}
		if err := copilot.Select(home, args[1], suffix, model, effort); err != nil {
			return err
		}
		fmt.Println("For first use or after upgrading, run source ~/.config/setupmjr/agent/copilot.sh in Bash or Zsh. Then use plain copilot.")
	default:
		return errors.New(usage)
	}
	return nil
}
