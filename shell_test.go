package copilot

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPlainCopilotAllProviderSwitches(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Bash/Zsh integration is exercised in Linux/WSL, not native PowerShell")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("Bash unavailable")
	}
	home := t.TempDir()
	t.Setenv("DEEPSEEK_API_KEY", "fake-deepseek-key")
	for _, provider := range []string{"github", "deepseek", "openai"} {
		if err := Select(home, provider, "", "", ""); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(EnvPath(home))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "fake-deepseek-key") {
			t.Fatal("selection stored a literal credential")
		}
		if err := os.WriteFile(filepath.Join(home, provider+".env"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	fake := `#!/bin/sh
set -eu
for expected do :; done
test "${COPILOT_PROVIDERS_CONFIG:-}" = /dev/null
test -z "${COPILOT_PROVIDER_BEARER_TOKEN:-}${COPILOT_PROVIDER_API_KEY_COMMAND:-}${COPILOT_PROVIDER_HEADERS:-}${COPILOT_PROVIDER_TRANSPORT:-}${COPILOT_PROVIDER_VISION:-}${COPILOT_PROVIDER_FUTURE_OVERRIDE:-}${OPENAI_ORG_ID:-}${OPENAI_PROJECT_ID:-}${OPENAI_BASE_URL:-}"
test -z "${OPENAI_API_KEY:-}${OPENAI_KEY:-}${OPENAI_API_KEY_PRO:-}${OPENAI_API_KEY_RESEARCH:-}${DEEPSEEK_API_KEY:-}"
# Any runtime help probe is a regression.
case "$expected" in providers|providers-env|--help) exit 40 ;; esac
case "$expected" in
openai)
    test "$COPILOT_OFFLINE" = true
    test "$COPILOT_PROVIDER_TYPE" = openai
    test "$COPILOT_PROVIDER_BASE_URL" = https://api.openai.com/v1
    test "$COPILOT_PROVIDER_WIRE_API" = responses
    test "$COPILOT_PROVIDER_API_KEY" = fake-openai-key
    test "$COPILOT_MODEL" = gpt-6.2-sol
    test "$COPILOT_PROVIDER_MAX_PROMPT_TOKENS" = 272000
    test "$COPILOT_PROVIDER_MAX_OUTPUT_TOKENS" = 128000
    test "$2" = --model && test "$3" = gpt-6.2-sol
    test "$4" = --reasoning-effort && test "$5" = medium
    ;;
deepseek)
    test "$COPILOT_OFFLINE" = true
    test "$COPILOT_PROVIDER_TYPE" = anthropic
    test "$COPILOT_PROVIDER_BASE_URL" = https://api.deepseek.com/anthropic
    test "$COPILOT_PROVIDER_API_KEY" = fake-deepseek-key
    test "$COPILOT_MODEL" = deepseek-flash
    test -z "${COPILOT_PROVIDER_WIRE_API:-}"
    ;;
github)
    test -z "${COPILOT_OFFLINE:-}"
    test -z "${COPILOT_PROVIDER_TYPE:-}${COPILOT_PROVIDER_BASE_URL:-}${COPILOT_PROVIDER_API_KEY:-}${COPILOT_MODEL:-}${COPILOT_PROVIDER_WIRE_API:-}"
    ;;
*) exit 31 ;;
esac
printf 'OK %s\n' "$expected"
`
	if err := os.WriteFile(filepath.Join(bin, "copilot"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	script := `set -eu
. "$HOME/.config/setupmjr/agent/copilot.sh"
. "$HOME/.config/setupmjr/agent/copilot.sh"
test "$(type -t copilot)" = function
for from in github deepseek openai; do
    cp "$HOME/$from.env" "$HOME/.config/setupmjr/agent/copilot.env"
    copilot "$from"
    for to in github deepseek openai; do
        cp "$HOME/$to.env" "$HOME/.config/setupmjr/agent/copilot.env"
        copilot "$to"
    done
done
test "$COPILOT_PROVIDER_BASE_URL" = parent-stale-endpoint
cp "$HOME/openai.env" "$HOME/.config/setupmjr/agent/copilot.env"
set -x
copilot openai
set +x
unset OPENAI_API_KEY OPENAI_KEY
if copilot openai; then exit 32; fi
cp "$HOME/deepseek.env" "$HOME/.config/setupmjr/agent/copilot.env"
unset DEEPSEEK_API_KEY
if copilot deepseek; then exit 33; fi
: > "$HOME/.config/setupmjr/agent/copilot.env"
export SETUPMJR_COPILOT_ROUTE=github
if copilot github; then exit 34; fi
`
	cmd := exec.Command(bash, "--noprofile", "--norc", "-c", script)
	cmd.Env = append(copilotShellTestEnvironment(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"),
		"OPENAI_KEY=fake-openai-key", "OPENAI_API_KEY_PRO=fake-pro-key", "OPENAI_API_KEY_RESEARCH=fake-research-key", "DEEPSEEK_API_KEY=fake-deepseek-key", "COPILOT_PROVIDER_BASE_URL=parent-stale-endpoint",
		"COPILOT_PROVIDER_API_KEY=parent-stale-key", "COPILOT_PROVIDER_BEARER_TOKEN=stale", "COPILOT_PROVIDER_API_KEY_COMMAND=stale",
		"COPILOT_PROVIDER_HEADERS=stale", "COPILOT_PROVIDER_TRANSPORT=websockets", "COPILOT_PROVIDERS_CONFIG=stale",
		"COPILOT_OFFLINE=true", "COPILOT_PROVIDER_VISION=true", "COPILOT_PROVIDER_FUTURE_OVERRIDE=stale",
		"OPENAI_ORG_ID=stale", "OPENAI_PROJECT_ID=stale", "OPENAI_BASE_URL=stale")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("plain copilot shell check failed: %v\n%s", err, output)
	}
	if strings.Count(string(output), "OK ") != 13 {
		t.Fatalf("unexpected launch count; missing credentials must never reach the binary:\n%s", output)
	}
	if strings.Contains(string(output), "fake-openai-key") || strings.Contains(string(output), "fake-deepseek-key") || strings.Contains(string(output), "parent-stale-key") {
		t.Fatal("traced launch disclosed credential material")
	}
	for _, custom := range []string{"alias copilot='printf user-alias'", "function copilot { printf user-function; }"} {
		cmd := exec.Command(bash, "--noprofile", "--norc", "-c", custom+"\n. \"$HOME/.config/setupmjr/agent/copilot.sh\"\n"+"alias copilot 2>/dev/null || copilot")
		cmd.Env = append(os.Environ(), "HOME="+home)
		output, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(output), "user-") {
			t.Fatal("overwrote an existing copilot alias or function")
		}
	}
}

func copilotShellTestEnvironment() []string {
	var env []string
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "COPILOT_PROVIDER") || strings.HasPrefix(name, "OPENAI_") || name == "DEEPSEEK_API_KEY" || name == "SETUPMJR_COPILOT_WRAPPER" || name == "SETUPMJR_COPILOT_ROUTE" || name == "COPILOT_OFFLINE" {
			continue
		}
		env = append(env, entry)
	}
	return env
}

func TestCopilotStatusDoesNotExposeCredential(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OPENAI_KEY", "fake-status-key-must-not-be-printed")
	if err := Select(home, "openai", "", "", ""); err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	Status(home)
	os.Stdout = previous
	_ = write.Close()
	output, _ := io.ReadAll(read)
	_ = read.Close()
	for _, want := range []string{"openai (configured route)", "https://api.openai.com/v1", "responses", "gpt-6.2-sol", "API key: present", "not a verified request"} {
		if !strings.Contains(string(output), want) {
			t.Fatalf("status missing %q", want)
		}
	}
	if strings.Contains(string(output), "fake-status-key") {
		t.Fatal("status disclosed a credential")
	}
}

func TestCopilotManagedFileRejectsSymlinkAndUsesPrivateMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions and symlinks")
	}
	home := t.TempDir()
	if err := Select(home, "openai", "", "", ""); err != nil {
		t.Fatal(err)
	}
	path := EnvPath(home)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("selection must be private")
	}
	target := filepath.Join(home, "unrelated")
	if err := os.WriteFile(target, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := Select(home, "openai", "", "", ""); err == nil {
		t.Fatal("followed selection symlink")
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "preserve" {
		t.Fatal("modified unrelated symlink target")
	}
}

func TestCopilotOpenAISuffixUsesOnlySelectedCredential(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell integration")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("Bash unavailable")
	}
	home := t.TempDir()
	if err := configureCopilotOpenAISelection(home, "pro", "gpt-example", "high"); err != nil {
		t.Fatal(err)
	}
	if got, err := currentCopilotOpenAISuffix(home); err != nil || got != "PRO" {
		t.Fatalf("suffix = %q, err = %v", got, err)
	}
	if model, effort, err := currentCopilotOpenAIOptions(home); err != nil || model != "gpt-example" || effort != "high" {
		t.Fatalf("model = %q, effort = %q, err = %v", model, effort, err)
	}
	authDir := filepath.Join(home, ".config", "setupmjr", "auth")
	if err := os.MkdirAll(authDir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string]string{"openai.token": "fake-default", "openai_pro.token": "fake-pro-file"} {
		if err := os.WriteFile(filepath.Join(authDir, name), []byte(key+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	fake := `#!/bin/sh
set -eu
test -z "${OPENAI_API_KEY:-}${OPENAI_KEY:-}${OPENAI_API_KEY_PRO:-}${OPENAI_API_KEY_RESEARCH:-}"
test "$COPILOT_OFFLINE" = true
test "$COPILOT_PROVIDERS_CONFIG" = /dev/null
test "$COPILOT_PROVIDER_API_KEY" = "$EXPECTED_KEY"
test "$COPILOT_MODEL" = gpt-example
test -z "${COPILOT_PROVIDER_MAX_PROMPT_TOKENS:-}${COPILOT_PROVIDER_MAX_OUTPUT_TOKENS:-}"
test "$2" = --model && test "$3" = gpt-example
test "$4" = --reasoning-effort && test "$5" = high
printf 'OK\n'
`
	if err := os.WriteFile(filepath.Join(bin, "copilot"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	script := `set -eu
. "$HOME/.config/setupmjr/agent/copilot.sh"
export EXPECTED_KEY=fake-pro-env OPENAI_API_KEY_PRO=fake-pro-env
copilot
unset OPENAI_API_KEY_PRO
export EXPECTED_KEY=fake-pro-file
copilot
rm "$HOME/.config/setupmjr/auth/openai_pro.token"
if copilot; then exit 32; fi
test "$OPENAI_API_KEY" = fake-default
test "$OPENAI_API_KEY_RESEARCH" = fake-other
`
	cmd := exec.Command(bash, "--noprofile", "--norc", "-c", script)
	cmd.Env = append(copilotShellTestEnvironment(), "HOME="+home, "PATH="+bin+":"+os.Getenv("PATH"), "OPENAI_API_KEY=fake-default", "OPENAI_API_KEY_RESEARCH=fake-other")
	if out, err := cmd.CombinedOutput(); err != nil || strings.Count(string(out), "OK\n") != 2 {
		t.Fatalf("suffix route failed: %v\n%s", err, out)
	}
}

func TestCopilotOpenAISolTokenCaps(t *testing.T) {
	for _, model := range []string{"gpt-6.1-sol", "gpt-6.2-sol"} {
		t.Run(model, func(t *testing.T) {
			home := t.TempDir()
			if err := configureCopilotOpenAISelection(home, "", model, ""); err != nil {
				t.Fatal(err)
			}
			content, err := os.ReadFile(EnvPath(home))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"export COPILOT_PROVIDER_MAX_PROMPT_TOKENS='272000'", "export COPILOT_PROVIDER_MAX_OUTPUT_TOKENS='128000'"} {
				if !strings.Contains(string(content), want) {
					t.Fatalf("missing Sol token cap %q", want)
				}
			}
		})
	}
}

func TestReloadManagedFunction(t *testing.T) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) {
			path, err := exec.LookPath(shell)
			if err != nil {
				t.Skip("shell unavailable")
			}
			home := t.TempDir()
			if err := Select(home, "github", "", "", ""); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, "copilot"), []byte("#!/bin/sh\ntest \"$2\" = 'two words' && exit 17\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
			script := `set -eu
wrapper="$HOME/.config/setupmjr/agent/copilot.sh"
SETUPMJR_COPILOT_WRAPPER=1
function copilot { echo ".config/setupmjr/agent/copilot.env SETUPMJR_COPILOT_ROUTE command copilot --no-auto-update invalid Copilot provider selection"; }
. "$wrapper"
copilot "two words" && exit 2 || test $? = 17
function copilot { echo old; }
_setupmjr_copilot_definition="$(typeset -f copilot)"
. "$wrapper"
copilot "two words" && exit 3 || test $? = 17
function copilot { echo custom; }
. "$wrapper"
test "$(copilot)" = custom
alias copilot='echo alias'
. "$wrapper"
alias copilot | grep -q 'echo alias'
`
			cmd := exec.Command(path, "-c", script)
			cmd.Env = []string{"HOME=" + home, "PATH=" + home + ":" + os.Getenv("PATH")}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}
