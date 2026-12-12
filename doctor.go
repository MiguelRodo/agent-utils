package copilot

import (
	"os"
	"path/filepath"
	"strings"
)

// Diagnose checks local authentication and the managed route without invoking Copilot.
func Diagnose(home string, report func(string, string)) {
	copilotProvider := Current(home)
	if copilotProvider == "unreadable" || copilotProvider == "custom" {
		report("FAIL", "Cannot identify managed Copilot configuration; check ~/.config/setupmjr/agent/copilot.env.")
		return
	}
	doctorCopilotAuth(copilotProvider, report)
	_, wrapperErr := os.Stat(filepath.Join(home, ".config", "setupmjr", "agent", "copilot.sh"))
	if wrapperErr == nil && (copilotProvider == "deepseek" || copilotProvider == "openai") {
		if !copilotKeyPresent(home, copilotProvider) {
			report("FAIL", "Selected Copilot API provider has no available credential in this environment; export the selected provider's key before plain copilot.")
		}
		report("WARN", "Managed Copilot route is loaded at launch by the Bash/Zsh function; run type copilot and check provider status. Parent-shell provider exports need not match. Actual API billing is not checked.")
	} else if copilotProvider == "deepseek" {
		key, err := os.ReadFile(deepSeekCredentialPath(home))
		if err != nil || strings.TrimSpace(string(key)) == "" {
			report("FAIL", "Managed Copilot DeepSeek credential missing, empty or unreadable; run setupmjr agent --auth deepseek.")
		}
		if os.Getenv("COPILOT_PROVIDER_BASE_URL") != copilotDeepSeekBaseURL || os.Getenv("COPILOT_PROVIDER_TYPE") != copilotDeepSeekProviderType || strings.TrimSpace(os.Getenv("COPILOT_PROVIDER_API_KEY")) == "" {
			report("FAIL", "Managed Copilot DeepSeek environment is not active; select the provider again and load copilot.sh. On native Windows configure the provider in your shell; Bash exports do not configure PowerShell.")
		}
	} else if copilotProvider == "openai" {
		report("FAIL", "Missing managed Copilot function. Select the provider again.")
	}
}
func doctorCopilotAuth(provider string, report func(string, string)) {
	if strings.TrimSpace(os.Getenv("COPILOT_PROVIDER_API_KEY")) != "" {
		report("WARN", "Copilot provider API key present; custom provider access is not validated.")
		return
	}
	if provider != "github" || os.Getenv("COPILOT_PROVIDER_TYPE") != "" {
		report("WARN", "Copilot uses a custom provider; check provider credentials and configuration locally.")
		return
	}
	for _, name := range []string{"COPILOT_GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"} {
		if value, set := os.LookupEnv(name); set {
			if strings.TrimSpace(value) == "" {
				report("FAIL", name+" is empty; unset it or supply a supported Copilot token.")
			} else if strings.HasPrefix(value, "ghp_") {
				report("FAIL", name+" contains an unsupported classic PAT; use a fine-grained PAT with Copilot Requests permission or run copilot login.")
			} else {
				report("WARN", name+" present; token validity and Copilot entitlement are not checked.")
			}
			return
		}
	}
	report("WARN", "Copilot authentication unverified: credentials may be in the OS credential store. If access fails, run copilot login; doctor does not start sign-in.")
}
