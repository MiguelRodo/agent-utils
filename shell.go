package copilot

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// This non-secret selection is sourced inside a subshell on every invocation.
// Clear stale helpers/tokens/headers as well as endpoints before selecting a route.
const copilotCleanEnvironment = `unset SETUPMJR_COPILOT_ROUTE SETUPMJR_COPILOT_OPENAI_SUFFIX SETUPMJR_COPILOT_OPENAI_EFFORT
unset COPILOT_OFFLINE
unset COPILOT_PROVIDER_TYPE
unset COPILOT_PROVIDER_BASE_URL
unset COPILOT_PROVIDER_API_KEY
unset COPILOT_PROVIDER_API_KEY_COMMAND
unset COPILOT_PROVIDER_BEARER_TOKEN
unset COPILOT_PROVIDER_WIRE_API
unset COPILOT_PROVIDER_TRANSPORT
unset COPILOT_PROVIDER_HEADERS
unset COPILOT_PROVIDER_MODEL_ID
unset COPILOT_PROVIDER_WIRE_MODEL
unset COPILOT_PROVIDER_AZURE_API_VERSION
unset COPILOT_PROVIDER_MAX_PROMPT_TOKENS
unset COPILOT_PROVIDER_MAX_OUTPUT_TOKENS
unset COPILOT_PROVIDER_VISION
unset COPILOT_MODEL
unset OPENAI_BASE_URL OPENAI_ORG_ID OPENAI_PROJECT_ID
export COPILOT_PROVIDERS_CONFIG=/dev/null
`

const copilotShellWrapper = `# Managed by setupmjr. Read the latest provider on each plain copilot invocation.
# Only reload our own function. A user can redefine it after startup.
if alias copilot >/dev/null 2>&1; then
    printf 'Existing copilot alias preserved; plain copilot is not managed.\n' >&2
    return 0
fi
if typeset -f copilot >/dev/null 2>&1; then
    # The original setupmjr function had a flag but no saved definition.
    case "${SETUPMJR_COPILOT_WRAPPER:-}:${_setupmjr_copilot_definition:-}:$(typeset -f copilot)" in
        1::*'.config/setupmjr/agent/copilot.env'*'SETUPMJR_COPILOT_ROUTE'*'command copilot --no-auto-update'*'invalid Copilot provider selection'*) ;;
        *) if [ "$(typeset -f copilot)" != "${_setupmjr_copilot_definition:-}" ]; then
               printf 'Existing copilot function preserved; plain copilot is not managed.\n' >&2
               return 0
           fi ;;
    esac
fi
    function copilot {
        (
            set +x # Never echo expanded credential assignments from a traced parent shell.
            if [ ! -r "$HOME/.config/setupmjr/agent/copilot.env" ]; then
                printf 'setupmjr: Copilot provider selection missing; select a provider again.\n' >&2
                return 1
            fi
            # Clear inherited provider overrides before sourcing even an older selection.
            _setupmjr_provider_names="$(env | sed -n 's/^\(COPILOT_PROVIDER_[A-Za-z0-9_]*\)=.*/\1/p')" || return 1
            while IFS= read -r _setupmjr_provider_name; do
                if [ -n "$_setupmjr_provider_name" ]; then
                    unset "$_setupmjr_provider_name" || return 1
                fi
            done <<EOF_SETUPMJR_PROVIDER_NAMES
$_setupmjr_provider_names
EOF_SETUPMJR_PROVIDER_NAMES
            unset SETUPMJR_COPILOT_ROUTE SETUPMJR_COPILOT_OPENAI_EFFORT COPILOT_OFFLINE COPILOT_PROVIDERS_CONFIG || return 1
            . "$HOME/.config/setupmjr/agent/copilot.env" || return 1
            # Empty registry prevents saved custom providers from taking precedence.
            export COPILOT_PROVIDERS_CONFIG=/dev/null || return 1
            # Strip all shared OpenAI credential exports before launch.
            # Only the selected provider key is passed to the API process.
            _setupmjr_openai_names="$(env | sed -n 's/^\(OPENAI_API_KEY_[A-Z0-9_][A-Z0-9_]*\)=.*/\1/p')" || return 1
            while IFS= read -r _setupmjr_openai_name; do
                if [ -n "$_setupmjr_openai_name" ]; then
                    unset "$_setupmjr_openai_name" || return 1
                fi
            done <<EOF_SETUPMJR_OPENAI_NAMES
$_setupmjr_openai_names
EOF_SETUPMJR_OPENAI_NAMES
            unset OPENAI_API_KEY OPENAI_KEY DEEPSEEK_API_KEY || return 1
            # Copilot validates the provider itself; do not parse CLI help on launch.
            case "${SETUPMJR_COPILOT_ROUTE:-}" in
                openai|deepseek)
                    if [ -z "${COPILOT_PROVIDER_BASE_URL:-}" ] || [ -z "${COPILOT_PROVIDER_TYPE:-}" ] || [ -z "${COPILOT_PROVIDER_API_KEY:-}" ]; then
                        printf 'setupmjr: incomplete Copilot API provider configuration; refusing to launch.\n' >&2; return 1
                    fi
                    # Offline mode means no GitHub-hosted model requests; the API endpoint is still remote.
                    export COPILOT_OFFLINE=true || return 1
                    ;;
                github) unset COPILOT_OFFLINE || return 1 ;;
            esac
            case "${SETUPMJR_COPILOT_ROUTE:-}" in
                openai) command copilot --no-auto-update --model "${COPILOT_MODEL:-gpt-6.2-sol}" --reasoning-effort "${SETUPMJR_COPILOT_OPENAI_EFFORT:-medium}" "$@" ;;
                github|deepseek) command copilot --no-auto-update "$@" ;;
                *) printf 'setupmjr: invalid Copilot provider selection; refusing to launch.\n' >&2; return 1 ;;
            esac
        )
    }
SETUPMJR_COPILOT_WRAPPER=1
_setupmjr_copilot_definition="$(typeset -f copilot)"
`

const (
	copilotOpenAIDefaultModel  = "gpt-6.2-sol"
	copilotOpenAIDefaultEffort = "medium"
)

var suffixPattern = regexp.MustCompile(`^[A-Z0-9_]+$`)
var copilotOpenAIModelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]*$`)

func OpenAIOptions(model, effort string) (string, string, error) {
	if model == "" {
		model = copilotOpenAIDefaultModel
	}
	if !copilotOpenAIModelPattern.MatchString(model) || strings.EqualFold(model, "auto") {
		return "", "", fmt.Errorf("invalid OpenAI API model ID %q; specify an explicit model", model)
	}
	if effort == "" {
		effort = copilotOpenAIDefaultEffort
	}
	switch effort {
	case "low", "medium", "high", "xhigh", "max":
	default:
		return "", "", fmt.Errorf("invalid reasoning effort %q; use low, medium, high, xhigh or max", effort)
	}
	return model, effort, nil
}

func configureCopilotOpenAISelection(home, suffix, model, effort string) error {
	model, effort, err := OpenAIOptions(model, effort)
	if err != nil {
		return err
	}
	suffix = strings.ToUpper(suffix)
	if suffix != "" && !suffixPattern.MatchString(suffix) {
		return fmt.Errorf("invalid OpenAI credential suffix")
	}
	envVar, filename := credential(suffix)
	content := copilotCleanEnvironment + `# Managed by setupmjr. OpenAI API is the active Copilot model provider.
SETUPMJR_COPILOT_ROUTE=openai
export COPILOT_PROVIDER_TYPE='openai'
export COPILOT_PROVIDER_BASE_URL='https://api.openai.com/v1'
export COPILOT_PROVIDER_WIRE_API='responses'
`
	content += "export COPILOT_MODEL=" + shellQuote(model) + "\n"
	content += "SETUPMJR_COPILOT_OPENAI_EFFORT=" + shellQuote(effort) + "\n"
	if model == "gpt-6.1-sol" || model == "gpt-6.2-sol" {
		content += `export COPILOT_PROVIDER_MAX_PROMPT_TOKENS='272000'
export COPILOT_PROVIDER_MAX_OUTPUT_TOKENS='128000'
`
	}
	content += "SETUPMJR_COPILOT_OPENAI_SUFFIX=" + suffix + "\n"
	content += fmt.Sprintf(`case "${%s:-}" in
    *[![:space:]]*) export COPILOT_PROVIDER_API_KEY="$%s" ;;
esac
`, envVar, envVar)
	if suffix == "" {
		content += `if [ -z "${COPILOT_PROVIDER_API_KEY:-}" ]; then
    case "${OPENAI_KEY:-}" in
        *[![:space:]]*) export COPILOT_PROVIDER_API_KEY="$OPENAI_KEY" ;;
    esac
fi
`
	}
	content += fmt.Sprintf(`if [ -z "${COPILOT_PROVIDER_API_KEY:-}" ] && [ -f "$HOME/.config/setupmjr/auth/%s" ] && [ ! -L "$HOME/.config/setupmjr/auth/%s" ] && [ -r "$HOME/.config/setupmjr/auth/%s" ]; then
    COPILOT_PROVIDER_API_KEY="$(cat "$HOME/.config/setupmjr/auth/%s")" || return 1
    export COPILOT_PROVIDER_API_KEY
fi
case "${COPILOT_PROVIDER_API_KEY:-}" in
    ""|*[[:space:]]*) printf 'OpenAI key missing or invalid; export the selected OPENAI_API_KEY variable or use setupmjr auth --openai with the selected suffix. No fallback to Copilot allowances.\n' >&2; return 1 ;;
esac
`, filename, filename, filename, filename)
	if err := writeCopilotEnv(home, content); err != nil {
		return err
	}
	fmt.Printf("Copilot provider selected: OpenAI API, Responses, %s (%s). No credential was changed.\n", model, effort)

	return nil
}

// Older managed selections predate suffix support and select the default key.
func currentCopilotOpenAISuffix(home string) (string, error) {
	content, err := os.ReadFile(EnvPath(home))
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(content), "\n") {
		if value, ok := strings.CutPrefix(line, "SETUPMJR_COPILOT_OPENAI_SUFFIX="); ok {
			if value != "" && !suffixPattern.MatchString(value) {
				return "", fmt.Errorf("invalid OpenAI credential suffix")
			}
			return value, nil

		}
	}
	return "", nil
}

func copilotKeyPresent(home, provider string) bool {
	switch provider {
	case "openai":
		suffix, err := currentCopilotOpenAISuffix(home)
		if err != nil {
			return false
		}
		envVar, filename := credential(suffix)
		if strings.TrimSpace(os.Getenv(envVar)) != "" || (suffix == "" && strings.TrimSpace(os.Getenv("OPENAI_KEY")) != "") {
			return true
		}
		info, err := os.Lstat(filepath.Join(home, ".config", "setupmjr", "auth", filename))
		return err == nil && info.Mode().IsRegular() && info.Size() > 0
	case "deepseek":
		if strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")) != "" {
			return true
		}
		info, err := os.Lstat(deepSeekCredentialPath(home))
		return err == nil && info.Mode().IsRegular() && info.Size() > 0
	default:
		return false
	}
}

// Read only the validated, non-secret model and effort from the managed selection.
func currentCopilotOpenAIOptions(home string) (string, string, error) {
	content, err := os.ReadFile(EnvPath(home))
	if err != nil {
		return "", "", err
	}
	var model, effort string
	for _, line := range strings.Split(string(content), "\n") {
		if value, ok := strings.CutPrefix(line, "export COPILOT_MODEL="); ok {
			model = strings.Trim(value, "'")
		}
		if value, ok := strings.CutPrefix(line, "SETUPMJR_COPILOT_OPENAI_EFFORT="); ok {
			effort = strings.Trim(value, "'")
		}
	}
	return OpenAIOptions(model, effort)
}

func Status(home string) {
	provider := Current(home)
	fmt.Printf("Copilot provider: %s (configured route)\n", provider)
	switch provider {
	case "openai":
		if model, effort, err := currentCopilotOpenAIOptions(home); err != nil {
			fmt.Println("OpenAI model or reasoning effort: invalid or unreadable")
		} else {
			fmt.Printf("Endpoint: https://api.openai.com/v1; wire API: responses; model: %s; reasoning: %s\n", model, effort)
		}
		fmt.Println("GitHub offline mode: enabled for API launches")
		if suffix, err := currentCopilotOpenAISuffix(home); err != nil {
			fmt.Println("OpenAI credential suffix: invalid or unreadable")
		} else if suffix == "" {
			fmt.Println("OpenAI credential suffix: (default)")
		} else {
			fmt.Printf("OpenAI credential suffix: %s\n", suffix)
		}
	case "deepseek":
		fmt.Printf("Endpoint: %s; wire API: anthropic; model: %s\n", copilotDeepSeekBaseURL, copilotDeepSeekModel)
		fmt.Println("GitHub offline mode: enabled for API launches")
	case "github":
		fmt.Println("Endpoint/wire API: GitHub-managed; model: Copilot default or your explicit selection; route: Copilot allowances")
	default:
		fmt.Println("Custom configuration; inspect provider settings locally.")
	}
	if provider == "openai" || provider == "deepseek" {
		if copilotKeyPresent(home, provider) {
			fmt.Println("API key: present in this environment or managed credential source (not validated)")
		} else {
			fmt.Println("API key: missing in this environment; launch will fail without fallback")
		}
	}
	fmt.Println("Plain copilot requires the managed Bash/Zsh function; run type copilot to check resolution.")
	fmt.Println("This reports configured routing, not a verified request or billing/grant ledger entry.")
}
