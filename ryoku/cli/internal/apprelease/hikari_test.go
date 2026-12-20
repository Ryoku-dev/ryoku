package apprelease

import (
	"context"
	"strings"
	"testing"
)

func TestHikariInstallAfterPromotion(t *testing.T) {
	other := strings.Repeat("b", 40)
	promoted := listRelease{tag: "v0.10.2"}
	for _, tc := range []struct {
		name, main, comparison string
		releases               []listRelease
		want                   string
	}{
		{"only stable", tagCommit, "identical", []listRelease{promoted}, "0.10.2-1"},
		{"older preview", tagCommit, "ahead", []listRelease{promoted, {tag: "v0.10.1", prerelease: true}}, "0.10.2-1"},
		{"newer preview", tagCommit, "ahead", []listRelease{promoted, {tag: "v0.10.3", prerelease: true}}, "0.10.3-1"},
		{"off main", other, "ahead", []listRelease{promoted}, ""},
		{"unpinned stable", tagCommit, "ahead", []listRelease{{tag: "v0.10.2", target: "main"}}, ""},
		{"draft", tagCommit, "ahead", []listRelease{{tag: "v0.10.2", draft: true}}, ""},
		{"off unstable", tagCommit, "diverged", []listRelease{promoted}, ""},
		{"wrong tag", tagCommit, "ahead", []listRelease{{tag: "v0.10.2", commit: other}}, ""},
		{"no checksum", tagCommit, "ahead", []listRelease{{tag: "v0.10.2", missingChecksum: true}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &listFixture{app: Hikari, mainSHA: tc.main, comparison: tc.comparison, releases: tc.releases}
			srv := f.server()
			defer srv.Close()
			var rec recorder
			c := lineClient(t, srv, Hikari.OnLine(UnstableLine), "", &rec)
			st, err := c.Ensure(context.Background())
			if tc.want == "" {
				if err == nil || rec.installs != 0 {
					t.Fatalf("accepted invalid release: %+v", st)
				}
			} else if err != nil || st.Installed != tc.want || rec.installs != 1 {
				t.Fatalf("install = %+v, err = %v, want %s", st, err, tc.want)
			}
		})
	}
}

// Hikari follows the same release contract as Ryoport: a vX.Y.Z tag, one
// hikari-<ver>-1-x86_64.pkg.tar.zst asset and its sha256 sidecar, no epoch.
func TestHikariReleaseContract(t *testing.T) {
	if err := Hikari.validate(); err != nil {
		t.Fatalf("stable validate: %v", err)
	}
	if err := Hikari.OnLine(UnstableLine).validate(); err != nil {
		t.Fatalf("unstable validate: %v", err)
	}
	const pkg = "hikari-0.3.0-1-x86_64.pkg.tar.zst"
	files := []asset{{Name: pkg}, {Name: pkg + ".sha256"}}
	name, version, err := resolveAsset(Hikari, "v0.3.0", files)
	if err != nil || name != pkg || version != "0.3.0-1" {
		t.Fatalf("got %q %q %v", name, version, err)
	}
	if !validRelInfo(Hikari, relInfo{Tag: "v0.3.0", Version: version, PkgAsset: name, ShaAsset: name + ".sha256"}) {
		t.Fatal("validRelInfo rejected a well-formed Hikari release")
	}
	// The contract pins pkgrel to 1 and the tag to a plain vX.Y.Z.
	for _, test := range []struct{ tag, asset string }{
		{"v0.3.0", "hikari-0.3.0-2-x86_64.pkg.tar.zst"},
		{"v0.3", "hikari-0.3-1-x86_64.pkg.tar.zst"},
		{"v0.3.0-rc1", "hikari-0.3.0-rc1-1-x86_64.pkg.tar.zst"},
		{"hikari-v0.3.0", "hikari-0.3.0-1-x86_64.pkg.tar.zst"},
	} {
		if _, _, err := resolveAsset(Hikari, test.tag, []asset{{Name: test.asset}}); err == nil {
			t.Errorf("accepted Hikari release %s / %s", test.tag, test.asset)
		}
	}
}
