package demo

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestTheDemoSkillIsTheDaemonsSkill compares demoSkill, the text the demo
// answers the harness skill op with, byte for byte against harness.Skill in
// onid's source (internal/harness/skill.go). The daemon's constant is a
// string literal or literals joined with +, all fixed at compile time, so the
// test reads the constant from the parsed source and evaluates each literal
// and each join; no part is skipped or compared loosely. It fails at the
// first byte where the two differ and skips when the daemon source is not
// beside the app.
func TestTheDemoSkillIsTheDaemonsSkill(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(mod)), "module ryoku/oni\n") {
		t.Skip("the daemon's source is not beside the app, so its skill cannot be read")
	}
	daemon := daemonSkill(t, filepath.Join(root, "internal", "harness", "skill.go"))
	if demoSkill == daemon {
		return
	}
	at := 0
	for at < len(demoSkill) && at < len(daemon) && demoSkill[at] == daemon[at] {
		at++
	}
	t.Fatalf("the demo's skill differs from harness.Skill at byte %d (demo %d bytes, daemon %d bytes):\ndemo:   %s\ndaemon: %s",
		at, len(demoSkill), len(daemon), excerpt(demoSkill, at), excerpt(daemon, at))
}

// daemonSkill is the value of the constant Skill in the daemon's file: its
// string literals joined with +, in source order.
func daemonSkill(t *testing.T, file string) string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("read the daemon's %s: %v", file, err)
	}
	var value func(ast.Expr) string
	value = func(e ast.Expr) string {
		switch x := e.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				if s, err := strconv.Unquote(x.Value); err == nil {
					return s
				}
			}
		case *ast.BinaryExpr:
			if x.Op == token.ADD {
				return value(x.X) + value(x.Y)
			}
		case *ast.ParenExpr:
			return value(x.X)
		}
		t.Fatalf("the daemon's Skill in %s is not a constant made of string literals and +", file)
		return ""
	}
	for _, decl := range parsed.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			spec := spec.(*ast.ValueSpec)
			for i, name := range spec.Names {
				if name.Name == "Skill" && i < len(spec.Values) {
					return value(spec.Values[i])
				}
			}
		}
	}
	t.Fatalf("the daemon's %s declares no constant Skill", file)
	return ""
}

// excerpt quotes the text around byte at, so a failure shows where the two
// texts part.
func excerpt(s string, at int) string {
	return strconv.Quote(s[max(at-60, 0):min(at+60, len(s))])
}
