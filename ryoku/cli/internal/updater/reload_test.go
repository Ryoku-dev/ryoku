package updater

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// A reload that failed used to return out of the update, so doctor and the
// post-update snapshot never ran (Void desktop PCs, 2.1.2). The path needs a
// live login1 to run, so this reads it: from the reload step to the guard
// release, nothing may return.
func TestAFailedReloadDoesNotEndTheUpdate(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "update.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var from, to token.Pos
	var update *ast.FuncDecl
	for _, decl := range file.Decls {
		if f, ok := decl.(*ast.FuncDecl); ok && f.Name.Name == "updateStage2" {
			update = f
		}
	}
	if update == nil {
		t.Fatal("no updateStage2")
	}
	ast.Inspect(update, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "at" && len(n.Args) == 1 {
				if lit, ok := n.Args[0].(*ast.BasicLit); ok && lit.Value == `"reload"` {
					from = n.Pos()
				}
			}
		case *ast.BasicLit:
			if n.Value == `"generation-guard-stop"` {
				to = n.Pos() // the last one is the release after the reload
			}
		}
		return true
	})
	if from == token.NoPos || to <= from {
		t.Fatal("the reload step or the guard release moved; point this test at them")
	}
	ast.Inspect(update, func(n ast.Node) bool {
		// closures return to their caller, not out of the update
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if r, ok := n.(*ast.ReturnStmt); ok && r.Pos() > from && r.Pos() < to {
			t.Errorf("the update returns at line %d, before doctor and the snapshot", fset.Position(r.Pos()).Line)
		}
		return true
	})
}

// A desktop that did not reload still ends the run as done, so the person is
// told on screen and in the Hub's window, not only in the log.
func TestTheClosingNoticeReachesTheCardAndTheHub(t *testing.T) {
	const line = "Updated. Log out and in once to use the new desktop."
	p := &publisher{}
	p.begin(pkgSteps)
	t.Cleanup(p.idle)
	p.notice(line)
	p.finish()
	if st := readRunState(t); st.Phase != "done" || st.Notice != line {
		t.Fatalf("published %q %q", st.Phase, st.Notice)
	}
	for _, mode := range []conMode{conPlain, conVerbose, conLive} {
		var out strings.Builder
		c := &console{w: &out, mode: mode}
		c.setNotice(line)
		c.finish()
		if !strings.Contains(out.String(), line) {
			t.Errorf("mode %v closing lines: %s", mode, out.String())
		}
	}
}
