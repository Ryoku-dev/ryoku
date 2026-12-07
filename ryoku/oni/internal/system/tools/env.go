package tools

import (
	"os"
	"strings"
)

// Suffixes that mark a variable as a credential whatever program it is for.
var credentialSuffixes = []string{"_KEY", "_TOKEN", "_SECRET", "_PASSWORD", "_PASSWD", "_CREDENTIALS", "_AUTH", "_PAT", "_COOKIE", "_SESSION"}

// Suffixes of connection strings, which are credentials only when they carry
// a user part (scheme://user:pass@host).
var connectionSuffixes = []string{"_DSN", "_URI"}

// Prefixes of the model providers, code hosts, package registries and
// clouds whose variables carry keys under names the suffixes miss, such as
// AWS_SESSION or OPENAI_ORG_ID. ONI_SESSION is the caller's own session
// token: a program an agent starts must not act as that session.
var credentialPrefixes = []string{
	"ANTHROPIC_", "OPENAI_", "OPENROUTER_", "GEMINI_", "GOOGLE_API", "DEEPSEEK_", "MISTRAL_", "GROQ_", "XAI_",
	"AWS_", "AZURE_", "CLOUDFLARE_", "STRIPE_",
	"GH_", "GITHUB_", "NPM_", "HF_",
	"ONI_SESSION",
}

// Common credential variables whose names follow no pattern.
var credentialNames = map[string]bool{
	"DATABASE_URL": true, "PGPASSFILE": true, "PGPASSWORD": true, "MYSQL_PWD": true,
	"REDIS_URL": true, "KUBECONFIG": true, "DOCKER_AUTH_CONFIG": true,
}

// Session variables whose names end like a credential but carry none.
var sessionNames = map[string]bool{"DESKTOP_SESSION": true}

// CleanEnv returns env without the daemon's own provider keys and the common
// credential variables listed above, and without malformed entries. It is a
// deny list: a secret under a name it does not know still passes, so it is no
// promise about everything in the environment.
func CleanEnv(env []string) []string {
	clean := make([]string, 0, len(env))
	for _, item := range env {
		name, value, ok := strings.Cut(item, "=")
		if !ok || name == "" || credentialName(name, value) {
			continue
		}
		clean = append(clean, item)
	}
	return clean
}

func credentialName(name, value string) bool {
	upper := strings.ToUpper(name)
	if sessionNames[upper] {
		return false
	}
	if credentialNames[upper] {
		return true
	}
	for _, suffix := range credentialSuffixes {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	for _, suffix := range connectionSuffixes {
		if strings.HasSuffix(upper, suffix) && strings.Contains(value, "://") && strings.Contains(value, "@") {
			return true
		}
	}
	for _, prefix := range credentialPrefixes {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

// childEnv is the environment of every program this package starts.
func childEnv() []string { return CleanEnv(os.Environ()) }
