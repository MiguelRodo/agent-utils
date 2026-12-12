package copilot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	copilotDeepSeekProviderType    = "anthropic"
	copilotDeepSeekBaseURL         = "https://api.deepseek.com/anthropic"
	copilotDeepSeekModel           = "deepseek-flash"
	copilotDeepSeekMaxPromptTokens = "840000"
	copilotDeepSeekMaxOutputTokens = "128000"
)

// Select updates the shared Copilot selection and function without editing startup files.
func Select(home, provider, suffix, model, effort string) error {
	provider, err := Provider(provider)
	if err != nil {
		return err
	}
	if provider == "openai" {
		return configureCopilotOpenAISelection(home, suffix, model, effort)
	}
	if suffix != "" || model != "" || effort != "" {
		return fmt.Errorf("suffix, model and effort require openai")
	}
	if provider == "deepseek" {
		return configureCopilotDeepSeek(home)
	}
	return configureCopilotGitHub(home)
}

func configureCopilotDeepSeek(home string) error {
	if !copilotKeyPresent(home, "deepseek") {
		return fmt.Errorf("DeepSeek credential is not configured; export DEEPSEEK_API_KEY or run setupmjr agent --auth deepseek first")
	}

	envContent := copilotCleanEnvironment + fmt.Sprintf(`# Managed by setupmjr. DeepSeek is the active Copilot model provider.
SETUPMJR_COPILOT_ROUTE=deepseek
export COPILOT_PROVIDER_TYPE=%s
export COPILOT_PROVIDER_BASE_URL=%s
export COPILOT_MODEL=%s
export COPILOT_PROVIDER_MAX_PROMPT_TOKENS=%s
export COPILOT_PROVIDER_MAX_OUTPUT_TOKENS=%s
if [ -n "${DEEPSEEK_API_KEY:-}" ]; then
    export COPILOT_PROVIDER_API_KEY="$DEEPSEEK_API_KEY"
elif [ -f "$HOME/.config/setupmjr/agent/auth/deepseek.key" ] && [ ! -L "$HOME/.config/setupmjr/agent/auth/deepseek.key" ] && [ -r "$HOME/.config/setupmjr/agent/auth/deepseek.key" ]; then
    export COPILOT_PROVIDER_API_KEY="$(cat "$HOME/.config/setupmjr/agent/auth/deepseek.key")"
fi
case "${COPILOT_PROVIDER_API_KEY:-}" in
    ""|*[[:space:]]*)
    printf 'DeepSeek key missing; export DEEPSEEK_API_KEY or run setupmjr agent --auth deepseek.\n' >&2
    return 1 ;;
esac
`,
		shellQuote(copilotDeepSeekProviderType),
		shellQuote(copilotDeepSeekBaseURL),
		shellQuote(copilotDeepSeekModel),
		shellQuote(copilotDeepSeekMaxPromptTokens),
		shellQuote(copilotDeepSeekMaxOutputTokens),
	)
	if err := writeCopilotEnv(home, envContent); err != nil {
		return err
	}

	fmt.Println("Copilot provider switched to DeepSeek Flash using DeepSeek's Anthropic-compatible endpoint.")

	return nil
}

func configureCopilotGitHub(home string) error {
	envContent := copilotCleanEnvironment + "# Managed by setupmjr. GitHub-managed Copilot models are active.\nSETUPMJR_COPILOT_ROUTE=github\n"
	if err := writeCopilotEnv(home, envContent); err != nil {
		return err
	}

	fmt.Println("Copilot provider switched to GitHub-managed models.")

	return nil
}

func writeCopilotEnv(home, content string) error {
	agentDir := filepath.Join(home, ".config", "setupmjr", "agent")
	if err := os.MkdirAll(agentDir, 0700); err != nil {
		return fmt.Errorf("create setupmjr agent directory: %w", err)
	}
	if err := os.Chmod(agentDir, 0700); err != nil {
		return fmt.Errorf("secure setupmjr agent directory: %w", err)
	}

	envPath := EnvPath(home)
	if err := writeCopilotManagedFile(envPath, content); err != nil {
		return fmt.Errorf("write Copilot provider environment: %w", err)
	}
	return writeCopilotManagedFile(filepath.Join(agentDir, "copilot.sh"), copilotShellWrapper)
}

// Atomic replacement prevents a concurrent launch from sourcing a partial
// selection and falling back to a different route. Never follow file symlinks.
func writeCopilotManagedFile(path, content string) error {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("managed Copilot path must be a regular file")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".copilot-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(content)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func Provider(value string) (string, error) {
	switch strings.ToLower(value) {
	case "o", "openai":
		return "openai", nil
	case "g", "github", "default":
		return "github", nil
	case "d", "deepseek":
		return "deepseek", nil
	default:
		return "", fmt.Errorf("unknown Copilot provider %q; use github (g), deepseek (d) or openai (o)", value)
	}
}

func EnvPath(home string) string {
	return filepath.Join(home, ".config", "setupmjr", "agent", "copilot.env")
}

func Current(home string) string {
	content, err := os.ReadFile(EnvPath(home))
	if err != nil {
		if os.IsNotExist(err) {
			return "github"
		}
		return "unreadable"
	}
	text := string(content)
	if strings.Contains(text, "COPILOT_PROVIDER_BASE_URL='https://api.openai.com/v1'") {
		return "openai"
	}
	if strings.Contains(text, "COPILOT_PROVIDER_BASE_URL="+shellQuote(copilotDeepSeekBaseURL)) {
		return "deepseek"
	}
	if strings.Contains(text, "unset COPILOT_PROVIDER_TYPE") {
		return "github"
	}
	return "custom"
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func deepSeekCredentialPath(home string) string {
	return filepath.Join(home, ".config", "setupmjr", "agent", "auth", "deepseek.key")
}

func credential(suffix string) (string, string) {
	if suffix == "" {
		return "OPENAI_API_KEY", "openai.token"
	}
	return "OPENAI_API_KEY_" + suffix, "openai_" + strings.ToLower(suffix) + ".token"
}
