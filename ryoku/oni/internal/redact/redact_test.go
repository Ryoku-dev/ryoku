package redact

import (
	"strings"
	"testing"
	"time"
)

func TestTextTakesOutEverySecretShape(t *testing.T) {
	tests := []struct{ name, input, secret string }{
		{"openai", "key sk-proj-a1B2c3D4e5F6g7H8i9J0", "sk-proj-a1B2c3D4e5F6g7H8i9J0"},
		{"anthropic", "ANTHROPIC sk-ant-api03-abcdefghijklmnopqrstuv", "sk-ant-api03-abcdefghijklmnopqrstuv"},
		{"github personal", "ghp_1234567890abcdefABCDEF", "ghp_1234567890abcdefABCDEF"},
		{"github oauth", "gho_1234567890abcdefABCDEF", "gho_1234567890abcdefABCDEF"},
		{"github user", "ghu_1234567890abcdefABCDEF", "ghu_1234567890abcdefABCDEF"},
		{"github server", "ghs_1234567890abcdefABCDEF", "ghs_1234567890abcdefABCDEF"},
		{"github fine-grained", "github_pat_11ABCDEFG0abcdefghijkl_mnop", "github_pat_11ABCDEFG0abcdefghijkl_mnop"},
		{"gitlab", "glpat-" + "xY12abCD34efGH56ijKL", "glpat-" + "xY12abCD34efGH56ijKL"}, // rashin-reviewer:allow gitlab-token
		{"aws", "id AKIAIOSFODNN7EXAMPLE here", "AKIAIOSFODNN7EXAMPLE"},
		{"slack", "xoxb-123456789012-abcdefABCDEF", "xoxb-123456789012-abcdefABCDEF"},
		{"google", "AIzaSyA1234567890abcdefghijklmnopqrs", "AIzaSyA1234567890abcdefghijklmnopqrs"},
		{"hugging face", "hf_aBcD1234eFgH5678iJkL", "hf_aBcD1234eFgH5678iJkL"},
		{"gate token", "oni-ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", "oni-ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"},
		{"ember", "emb_4f9c2a7b1e8d3f6a0c5b", "emb_4f9c2a7b1e8d3f6a0c5b"},
		{"authorization header", "Authorization: Basic dXNlcjpwYXNz", "dXNlcjpwYXNz"},
		{"authorization json", `{"authorization": "Token abcdef"}`, "abcdef"},
		{"api key header", "x-api-key: plainvalue", "plainvalue"},
		{"bearer", `curl -H "Bearer abc.def.ghi"`, "abc.def.ghi"},
		{"url credential", "git clone https://me:hunter2pass@example.com/repo.git", "hunter2pass"},
		{"password assignment", "password=hunter2", "hunter2"},
		{"token query", "https://x.example/cb?code=1&token=abcdef&state=2", "abcdef"},
		{"secret yaml", "client_secret: shh-quiet", "shh-quiet"},
		{"api key env", "export OPENAI_API_KEY='quoted value'", "quoted value"},
		{"aws secret env", "AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI", "wJalrXUtnFEMI"},
		{"json token", `{"refresh_token":"r-123","x":1}`, "r-123"},
		{"jwt", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.c2lnbmF0dXJl", "eyJzdWIiOiIxIn0"},
		{"private key", "a\n-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk\n-----END OPENSSH PRIVATE KEY-----\nz", "b3BlbnNzaC1rZXk"}, // rashin-reviewer:allow private-key
		{"unterminated key", "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA", "MIIEowIBAAKCAQEA"},                                       // rashin-reviewer:allow private-key
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Text(test.input)
			if strings.Contains(got, test.secret) || !strings.Contains(got, Mark) {
				t.Fatalf("Text(%q) = %q", test.input, got)
			}
			if again := Text(got); again != got {
				t.Fatalf("a second pass changed %q to %q", got, again)
			}
		})
	}
}

func TestTextKeepsWhatAroundTheSecret(t *testing.T) {
	got := Text("a\n-----BEGIN EC PRIVATE KEY-----\nMHcC\n-----END EC PRIVATE KEY-----\nz") // rashin-reviewer:allow private-key
	if got != "a\n"+Mark+"\nz" {
		t.Fatalf("private key block: %q", got)
	}
	if got := Text("https://me:pw1234@example.com/x"); got != "https://"+Mark+"@example.com/x" {
		t.Fatalf("url: %q", got)
	}
	if got := Text("Authorization: Bearer abc123"); got != "Authorization: "+Mark {
		t.Fatalf("header: %q", got)
	}
}

func TestTextLeavesOrdinaryTextAlone(t *testing.T) {
	for _, text := range []string{
		"The token expired, so sign in again.",
		"max_tokens: 1024, input_tokens: 77",
		"tokenizer: cl100k_base",
		"cat /etc/passwd: No such file or directory",
		"/home/nero/.ssh/id_ed25519 and ~/.config/ryoku/oni/gate.json",
		"commit 3f2a9c1d4b5e6f708192a3b4c5d6e7f8091a2b3c",
		"id 123e4567-e89b-12d3-a456-426614174000",
		"read the sk-learn-tutorial-for-everyone page",
		"the bearer of bad news",
		"call hf_hub_download_and_cache from python",
		"ssh://git@github.com/ryoku-dev/ryoku.git",
		"PWD=/home/nero/Work/hyperion",
		"Oni keeps a secret store called Kura.",
	} {
		if got := Text(text); got != text {
			t.Errorf("Text(%q) = %q", text, got)
		}
	}
}

func TestTextIsLinear(t *testing.T) {
	inputs := []string{
		strings.Repeat("token=", 1<<16),
		strings.Repeat("-----BEGIN RSA PRIVATE KEY-----", 1<<12), // rashin-reviewer:allow private-key
		"token " + strings.Repeat("a", 1<<20),
		strings.Repeat("sk-", 1<<16),
		strings.Repeat("https://a:", 1<<15),
	}
	for _, input := range inputs {
		// a quadratic pass over these inputs takes hours, so a bound loose
		// enough for a race build still catches one
		start := time.Now()
		Text(input)
		if elapsed := time.Since(start); elapsed > 20*time.Second {
			t.Fatalf("Text took %v on %d bytes", elapsed, len(input))
		}
	}
}
