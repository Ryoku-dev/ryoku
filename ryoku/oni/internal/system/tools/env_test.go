package tools

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCleanEnvStripsCredentials(t *testing.T) {
	kept := []string{
		"HOME=/home/a", "PATH=/usr/bin", "LANG=en_US.UTF-8", "TERM=xterm-256color",
		"XDG_RUNTIME_DIR=/run/user/1000", "WAYLAND_DISPLAY=wayland-1", "DISPLAY=:0",
		"DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus", "SSH_AUTH_SOCK=/run/user/1000/ssh",
		"EDITOR=vi", "KEYBOARD=us", "TOKENIZERS_PARALLELISM=false", "GOOGLE_CLOUD_PROJECT=p",
		"ONI=1", "VALUE_WITH_EQUALS=a=b", "DESKTOP_SESSION=example",
		"LOCAL_DSN=file:cache.db", "SCHEMA_URI=https://example.org/schema", "MAIL_URI=mailto:a@example.org",
	}
	stripped := []string{
		"OPENAI_API_KEY=sk-1", "SOME_SERVICE_KEY=k", "DEPLOY_TOKEN=t", "APP_SECRET=s", "DB_PASSWORD=p",
		"FTP_PASSWD=p", "GOOGLE_APPLICATION_CREDENTIALS=/k.json", "PROXY_AUTH=u:p", "github_token=t",
		"ANTHROPIC_BASE_URL=https://x", "OPENROUTER_REFERER=x", "GEMINI_MODEL=g", "GOOGLE_API_KEY=k",
		"AWS_ACCESS_KEY_ID=a", "AWS_SESSION=s", "AZURE_TENANT_ID=t", "GH_HOST=h", "GITHUB_ACTOR=a",
		"NPM_CONFIG_USERCONFIG=x", "HF_HOME=/h", "CLOUDFLARE_ACCOUNT_ID=a", "STRIPE_ACCOUNT=a",
		"ONI_SESSION=s", "ONI_SESSION_ID=s",
		"DATABASE_URL=postgres://u:p@db/app", "PGPASSFILE=/home/a/.pgpass", "PGPASSWORD=p", "MYSQL_PWD=p",
		"REDIS_URL=redis://:p@cache:6379", "KUBECONFIG=/home/a/.kube/config", "DOCKER_AUTH_CONFIG={}",
		"GITLAB_PAT=glpat-1", "SENTRY_DSN=https://key@sentry.example.org/1", "MONGO_URI=mongodb://u:p@db",
		"BROWSER_COOKIE=c", "APP_SESSION=s",
	}
	env := append(append([]string{"=broken", "NOEQUALS"}, stripped...), kept...)
	got := CleanEnv(env)
	if !reflect.DeepEqual(got, kept) {
		t.Fatalf("CleanEnv kept %q, want %q", got, kept)
	}
}

func TestChildrenRunWithoutCredentials(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-secret")
	t.Setenv("GITHUB_TOKEN", "ghp_secret")
	t.Setenv("ONI_SESSION", "session-secret")
	t.Setenv("ONI_TEST_VISIBLE", "visible")
	value, err := Execute(context.Background(), []string{"exec", "/usr/bin/env"}, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	out := value.(toolExecResult).Stdout
	for _, secret := range []string{"sk-ant-secret", "ghp_secret", "session-secret"} {
		if strings.Contains(out, secret) {
			t.Fatalf("a program started for an agent can read %q", secret)
		}
	}
	if !slices.Contains(strings.Split(out, "\n"), "ONI_TEST_VISIBLE=visible") {
		t.Fatalf("an ordinary variable was dropped: %q", out)
	}

	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "env")
	t.Setenv("PATH", bin)
	t.Setenv("TOOL_TEST_LOG", log)
	toolTestFile(t, filepath.Join(bin, "xdg-open"), "#!/bin/sh\n/usr/bin/env > \"$TOOL_TEST_LOG.tmp\" && /usr/bin/mv \"$TOOL_TEST_LOG.tmp\" \"$TOOL_TEST_LOG\"\n", 0o755)
	if _, err := Execute(context.Background(), []string{"browser", "open", "https://example.org/"}, allowAll); err != nil {
		t.Fatal(err)
	}
	launched := waitRead(t, log)
	if strings.Contains(launched, "ghp_secret") || !strings.Contains(launched, "ONI_TEST_VISIBLE=visible") {
		t.Fatalf("launcher environment: %q", launched)
	}
}

func TestExecRunsInTheCallersDirectory(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	dir := t.TempDir()
	toolTestFile(t, filepath.Join(dir, "sub", "file"), "abcd", 0o644)
	env := allowAll
	env.Cwd = dir
	value, err := Execute(context.Background(), []string{"exec", "/bin/pwd"}, env)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(value.(toolExecResult).Stdout); got != dir {
		t.Fatalf("ran in %q, want %q", got, dir)
	}
	value, err = Execute(context.Background(), []string{"system", "disk-usage", "sub"}, env)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(toolDiskUsageResult)
	if result.Path != filepath.Join(dir, "sub") || len(result.Entries) != 1 || result.Entries[0].Bytes != 4 {
		t.Fatalf("relative disk usage: %+v", result)
	}
}

func waitRead(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil {
			return string(data)
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never appeared: %v", path, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
