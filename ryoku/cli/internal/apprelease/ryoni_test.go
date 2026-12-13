package apprelease

import "testing"

func TestRyoniDesktopSeries(t *testing.T) {
	if err := Ryoni.OnLine(HyperionLine).validate(); err != nil {
		t.Fatal(err)
	}
	const pkg = "ryoni-0.1.0-1-x86_64.pkg.tar.zst"
	files := []asset{{Name: pkg}, {Name: pkg + ".sha256"}, {Name: "ryoni-linux-x86_64.tar.gz"}}
	name, version, err := resolveAsset(Ryoni, "ryoni-v0.1.0", files)
	if err != nil || name != pkg || version != "0.1.0-1" || !validRelInfo(Ryoni, relInfo{Tag: "ryoni-v0.1.0", Version: version, PkgAsset: name, ShaAsset: name + ".sha256"}) {
		t.Fatalf("got %q %q %v", name, version, err)
	}
	for _, tag := range []string{"v0.1.0", "ryoni-0.1.0", "ryoni-v0.1.1", "ryoni-v0.1.0/extra"} {
		if _, _, err := resolveAsset(Ryoni, tag, files); err == nil {
			t.Errorf("accepted wrong release %s", tag)
		}
	}
	if validTag(Ryotunes, "ryoni-v0.1.0") || validTag(Ryoport, "ryoni-v1.2.3") {
		t.Fatal("another app accepted a Ryoni release")
	}
}
