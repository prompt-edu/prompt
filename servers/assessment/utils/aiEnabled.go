package utils

import promptSDK "github.com/prompt-edu/prompt-sdk"

// AIEnabled reports the AI_ENABLED switch. Without it the AI provider key routes are not
// registered and the client hides the AI settings.
func AIEnabled() bool {
	return promptSDK.GetEnv("AI_ENABLED", "false") == "true"
}
