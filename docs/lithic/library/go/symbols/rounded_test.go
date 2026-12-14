package symbols

import "testing"

func TestRoundedIsTheSameSymbolInAnotherDrawing(t *testing.T) {
	drawing := Rounded(Home)
	if len(drawing) == 0 || string(drawing) == string(Home) {
		t.Fatal("Home has no Rounded drawing of its own")
	}
	if Rounded([]byte{1}) != nil || Rounded(nil) != nil {
		t.Fatal("data from outside the package has a Rounded drawing")
	}
}
