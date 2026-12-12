# agentmjr

Select the route used by plain `copilot` in Bash or Zsh. The CLI and Go package
share the Copilot selection with [setupmjr](https://github.com/MiguelRodo/setupmjr).
They work independently of setupmjr. Install GitHub Copilot CLI separately.

## Install or update

Since v0.2.0, the repository, Go module and command use `agentmjr`. If
you installed `agent-utils` v0.1.0, update your scripts and remove that
executable after checking its path. Your existing Copilot selection still works.

On Linux, including WSL and HPC, use the same commands for an upgrade with
the desired [release](https://github.com/MiguelRodo/agentmjr/releases) tag.
The download and checksum check finish before replacing the local executable.

```bash
(
  set -eu
  version=v0.2.0
  case "$(uname -m)" in x86_64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) exit 1 ;; esac
  archive="agentmjr_linux_$arch.tar.gz"
  base="https://github.com/MiguelRodo/agentmjr/releases/download/$version"
  mkdir -p "$HOME/.local/bin"
  stage="$(mktemp -d "$HOME/.local/bin/.agentmjr.XXXXXXXX")"
  trap 'rm -rf "$stage"' EXIT
  cd "$stage"
  curl -fsSLO "$base/$archive"
  curl -fsSLO "$base/checksums.txt"
  awk -v f="$archive" '$2==f' checksums.txt | sha256sum -c -
  tar -xzf "$archive" agentmjr
  ./agentmjr --version
  mv -f agentmjr "$HOME/.local/bin/agentmjr"
)
export PATH="$HOME/.local/bin:$PATH"
```

Alternatively on Linux or macOS with Go 1.25 or newer, run
`GOBIN="$HOME/.local/bin" go install github.com/MiguelRodo/agentmjr/cmd/agentmjr@v0.2.0`.
Native PowerShell and editor extensions do not load the shell integration.

## Use

```bash
agentmjr select github
source ~/.config/setupmjr/agent/copilot.sh
type copilot
agentmjr status
agentmjr doctor
copilot
```

Load the function in each new shell or source it from your startup file.
After upgrading, repeat your desired selection and source the function once.
It recognises the previous setupmjr wrapper and preserves existing aliases
and user functions. If an older definition is unrecognised, start a fresh
shell. Only load `copilot.sh`. The adjacent `copilot.env` is private to the
function. The CLI rewrites these two managed files and leaves startup files
and credentials alone. Switch routes without reloading the function.

```bash
agentmjr select openai
agentmjr select openai --suffix PRO --model gpt-6.2-sol --effort high
agentmjr select deepseek
agentmjr select github
```

- OpenAI uses the Responses API at `https://api.openai.com/v1`. The default
  is GPT-6.2 Sol at medium effort. Sol 6.1 and 6.2 use 272,000 input and
  128,000 output tokens. Efforts are low, medium, high, xhigh and max.
  Export `OPENAI_API_KEY` or `OPENAI_KEY` in the launching shell, or use an
  existing `~/.config/setupmjr/auth/openai.token`. With `--suffix PRO`, only
  `OPENAI_API_KEY_PRO` and `openai_pro.token` qualify.
- DeepSeek Flash uses the Anthropic-compatible endpoint. Export
  `DEEPSEEK_API_KEY` or provision `~/.config/setupmjr/agent/auth/deepseek.key`
  with `setupmjr agent --auth deepseek` before selecting it.
- Both direct routes set `COPILOT_OFFLINE=true` for GitHub services, require
  the selected key and still contact the remote API when you use Copilot.
  GitHub mode returns to GitHub-managed models and allowances. The wrapper
  removes stale routing variables and other managed API keys in the child.
  The parent keeps its environment.

`status` reports local configuration. `doctor` checks PATH and credential
availability, returning a failure on missing prerequisites. Neither command
makes inference requests, checks key validity or proves billing. Use
`type copilot` to check the current shell. Direct executable calls, including
[pj](https://github.com/MiguelRodo/pj) launches, bypass Bash/Zsh functions.

setupmjr remains responsible for startup blocks, vendor installations,
credential storage, Codex provisioning and opt-in subagents. To stop using
this integration, remove its source line or setupmjr's marked Copilot
startup blocks and open a new shell. You can keep the selection for reuse.

## Development

Run `go test ./...`, `go vet ./...` and `go build ./cmd/agentmjr`.
Tests use temporary homes and fake vendor executables. The release workflow
runs tests on main before creating a semantic version tag and GitHub assets.
