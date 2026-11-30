package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

// The faces' legacy "ii" style becomes Ryoku style where a plate was on and the
// set's original style elsewhere; their Stage options move into the item's
// settings without overwriting a value the item already holds, a copy stays
// beside stage-editor.json, the editor's own keys stay, and a second run is a
// no-op.
func TestReconcileIiFacesStore(t *testing.T) {
	perfTestHome(t)
	widgetsPath, stagePath, settingsPath, backupPath := iiFacesPaths()

	if r := reconcileIiFacesStore(false); r.status != recOK {
		t.Fatalf("no stores: status=%s detail=%q, want ok", r.status.label(), r.detail)
	}

	widgets := `{"clockEnabled":true,"iiClockCookieEnabled":true,"iiClockCookieStyle":"ii","iiClockCookieBg":"card",` +
		`"iiWeatherPillStyle":"ii","iiWeatherPillBg":"none","contributed":{"iiPhoto1x1Style":"ii","iiPhoto1x1X":264,` +
		`"pyClockStyle":"ii"},"monitors":{"DP-1":{"iiClockCookieX":40}}}`
	writeTestStore(t, widgetsPath, widgets)
	if err := os.MkdirAll(filepath.Dir(stagePath), 0o755); err != nil {
		t.Fatal(err)
	}
	stage := `{"configVersion":29,"background":{"widgets":{"gridStep":10,"enableSnap":true,"colorScheme":"mint",` +
		`"tintOpacity":0.4,"clock_cookie":{"enable":false,"sides":9},"photo_1x1":{"path":"/p.png"}},"activeWidgets":[]}}`
	writeTestStore(t, stagePath, stage)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestStore(t, settingsPath, `{"background":{"widgets":{"clock_cookie":{"sides":12}}}}`)

	if r := reconcileIiFacesStore(true); r.status != recWouldFix {
		t.Fatalf("check: status=%s detail=%q, want would-fix", r.status.label(), r.detail)
	}
	if got, _ := os.ReadFile(stagePath); string(got) != stage {
		t.Fatalf("check-only mutated stage-editor.json: %s", got)
	}
	if r := reconcileIiFacesStore(false); r.status != recFixed {
		t.Fatalf("fix: status=%s detail=%q, want fixed", r.status.label(), r.detail)
	}

	w := readTestStore(t, widgetsPath)
	if w["iiClockCookieStyle"] != "ryoku" || w["iiWeatherPillStyle"] != iiFacesOriginalStyle {
		t.Errorf("top-level styles: %v %v", w["iiClockCookieStyle"], w["iiWeatherPillStyle"])
	}
	if dig(w, "contributed", "iiPhoto1x1Style") != iiFacesOriginalStyle || dig(w, "contributed", "pyClockStyle") != "ii" {
		t.Errorf("contributed styles: %v", w["contributed"])
	}
	if w["clockEnabled"] != true || dig(w, "monitors", "DP-1", "iiClockCookieX") != float64(40) {
		t.Errorf("unrelated widget keys were lost: %v", w)
	}

	s := readTestStore(t, stagePath)
	if dig(s, "background", "widgets", "clock_cookie") != nil || dig(s, "background", "widgets", "colorScheme") != nil {
		t.Errorf("face options left in stage-editor.json: %v", dig(s, "background", "widgets"))
	}
	if dig(s, "background", "widgets", "gridStep") != float64(10) || dig(s, "background", "widgets", "enableSnap") != true {
		t.Errorf("editor keys were lost: %v", dig(s, "background", "widgets"))
	}

	item := readTestStore(t, settingsPath)
	if dig(item, "background", "widgets", "clock_cookie", "sides") != float64(12) {
		t.Errorf("item value overwritten: %v", dig(item, "background", "widgets", "clock_cookie"))
	}
	if dig(item, "background", "widgets", "clock_cookie", "enable") != false ||
		dig(item, "background", "widgets", "photo_1x1", "path") != "/p.png" ||
		dig(item, "background", "widgets", "colorScheme") != "mint" {
		t.Errorf("face options not carried: %v", dig(item, "background", "widgets"))
	}

	backup := readTestStore(t, backupPath)
	if dig(backup, "background", "widgets", "clock_cookie", "sides") != float64(9) {
		t.Errorf("legacy copy missing: %v", backup)
	}

	if r := reconcileIiFacesStore(false); r.status != recOK {
		t.Fatalf("second run: status=%s detail=%q, want ok", r.status.label(), r.detail)
	}
}
