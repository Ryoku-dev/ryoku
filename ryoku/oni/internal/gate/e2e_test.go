package gate

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/settings"
)

// e2eAnswer is the only thing the scripted provider ever says.
const e2eAnswer = "ONI-GATE-E2E-ANSWER"

// TestHarnessesThroughTheGate runs the real claude, codex and pi for one
// prompt each through a Gate whose only provider is a scripted Chat
// Completions server, in throwaway homes under the directory ONI_GATE_E2E
// names. Nothing reaches a real provider, and no real home or key is read.
func TestHarnessesThroughTheGate(t *testing.T) {
	root := os.Getenv("ONI_GATE_E2E")
	if root == "" {
		t.Skip("set ONI_GATE_E2E to a scratch directory to run the harnesses")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(root, "run-")
	if err != nil {
		t.Fatal(err)
	}
	script := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		content, _ := json.Marshal(e2eAnswer)
		io.WriteString(w, `data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"m1","choices":[{"index":0,"delta":{"role":"assistant","content":`+string(content)+`},"finish_reason":null}]}`+"\n\n")
		io.WriteString(w, `data: {"id":"c1","object":"chat.completion.chunk","created":1,"model":"m1","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":3,"total_tokens":8}}`+"\n\ndata: [DONE]\n\n")
	}))
	defer script.Close()

	// built-in providers are off until chosen, so only the test's own
	// providers can be asked
	cfg := defaultConfig()
	cfg.Local = map[string]string{}
	for _, id := range local.IDs {
		cfg.Local[id] = "http://127.0.0.1:1/v1"
	}
	cfg.Custom = []catalog.Provider{{ID: "script", Name: "Script", Tier: catalog.TierFree, Protocol: "chat", BaseURL: script.URL, Auth: catalog.AuthNone, AllowPrivate: true,
		Models: []catalog.Model{{ID: "m1", Name: "M1", Tools: true, Context: 1000000, QualityRank: 1}}}}
	configPath := filepath.Join(root, "gate", "gate.json")
	if err := settings.WriteFile(configPath, cfg); err != nil {
		t.Fatal(err)
	}
	g, err := Open(Options{ConfigPath: configPath, LedgerPath: filepath.Join(root, "gate", "ledger.db"), SavedDir: filepath.Join(root, "gate", "saved")})
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go g.Serve(ctx, l)
	base := "http://" + l.Addr().String()
	token, err := g.ClientToken("e2e")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range g.Clients() {
		c.Mapping = map[string]string{"*": "script/m1"}
		if _, err := g.PutClient(c); err != nil {
			t.Fatal(err)
		}
	}

	prompt := "Reply with one short sentence."
	runs := []struct {
		name  string
		setup func(home string) ([]string, []string)
	}{
		{"claude", func(home string) ([]string, []string) {
			return []string{"claude", "-p", prompt, "--model", "claude-sonnet-4-5", "--output-format", "text"},
				[]string{"ANTHROPIC_BASE_URL=" + base, "ANTHROPIC_API_KEY=" + token, "DISABLE_AUTOUPDATER=1", "DISABLE_TELEMETRY=1",
					"DISABLE_ERROR_REPORTING=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"}
		}},
		{"codex", func(home string) ([]string, []string) {
			dir := filepath.Join(home, ".codex")
			must(t, os.MkdirAll(dir, 0o700))
			toml := "model = \"gpt-5.5\"\nmodel_provider = \"oni\"\n\n[model_providers.oni]\nname = \"Oni\"\nbase_url = \"" + base + "/s/" + token + "/v1\"\nwire_api = \"responses\"\n"
			must(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte(toml), 0o600))
			return []string{"codex", "exec", "--skip-git-repo-check", prompt}, []string{"CODEX_HOME=" + dir}
		}},
		{"pi", func(home string) ([]string, []string) {
			dir := filepath.Join(home, ".pi", "agent")
			must(t, os.MkdirAll(dir, 0o700))
			models, _ := json.Marshal(map[string]any{"providers": map[string]any{"oni": map[string]any{
				"baseUrl": base + "/v1", "api": "openai-completions", "apiKey": token,
				"models": []map[string]string{{"id": "oni/auto", "name": "Oni auto"}},
			}}})
			must(t, os.WriteFile(filepath.Join(dir, "models.json"), models, 0o600))
			return []string{"pi", "-p", "--provider", "oni", "--model", "oni/auto", prompt}, []string{"PI_CODING_AGENT_DIR=" + dir}
		}},
	}
	for _, run := range runs {
		t.Run(run.name, func(t *testing.T) {
			home := filepath.Join(root, run.name)
			must(t, os.MkdirAll(home, 0o700))
			argv, extra := run.setup(home)
			path, err := exec.LookPath(argv[0])
			if err != nil {
				t.Skipf("%s is not installed", argv[0])
			}
			runCtx, stop := context.WithTimeout(ctx, 3*time.Minute)
			defer stop()
			cmd := exec.CommandContext(runCtx, path, argv[1:]...)
			cmd.Dir = home
			cmd.Stdin = strings.NewReader("")
			cmd.Env = append([]string{
				"HOME=" + home, "PATH=" + filepath.Dir(path) + ":/usr/local/bin:/usr/bin:/bin", "TERM=dumb", "LANG=C.UTF-8",
				"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
				"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"), "XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
			}, extra...)
			out, err := cmd.CombinedOutput()
			t.Logf("$ %s\n%s", strings.Join(argv, " "), out)
			if err != nil || !strings.Contains(string(out), e2eAnswer) {
				t.Fatalf("%s did not print the scripted answer: %v", run.name, err)
			}
		})
	}
	rows, err := g.Requests(wireRequests(50))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows.Rows {
		t.Logf("booked: %s %s asked %s, answered by %s/%s, status %d, %s", row.Harness, row.Protocol, row.Requested, row.Provider, row.Model, row.Status, row.Reason)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
