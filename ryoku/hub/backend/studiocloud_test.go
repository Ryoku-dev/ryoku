package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cloudFixture = `ply
format ascii 1.0
comment TextureFile private.jpg
element vertex 2
property float z
property double y
property float x
property uchar red
property uchar green
property uchar blue
end_header
0 0 -1 10 20 30
0 1 1 255 90 20
`

func TestStudioCloudRoundTrip(t *testing.T) {
	studioCLIHome(t)
	id, dir := studioTestCreate(t, "Stars")
	path := filepath.Join(t.TempDir(), "stars.ply")
	if err := os.WriteFile(path, []byte(cloudFixture), 0600); err != nil {
		t.Fatal(err)
	}
	before, _ := studioMD5(dir)
	var patch struct {
		Card   studioCard
		Points int
		Layers []studioLayer
		Assets map[string]studioAsset
		Hide   string
	}
	if err := json.Unmarshal([]byte(studioSay(t, "cloud", id, path, "--patch")), &patch); err != nil {
		t.Fatal(err)
	}
	if after, err := studioMD5(dir); err != nil || after != before || patch.Points != 2 || patch.Card.Scene.Preset != "cloud" ||
		!patch.Card.Sticker.Enabled || !patch.Card.Sticker.Back || len(patch.Layers) != 0 || len(patch.Assets) != 0 || patch.Hide != "" {
		t.Fatalf("invalid cloud patch: %+v, %v", patch, err)
	}
	if got := studioSay(t, "cloud", id, path); got != `{"points":2}` {
		t.Fatalf("import returned %s", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	p, _, err := studioLoad(id)
	if err != nil {
		t.Fatal(err)
	}
	cloud := p.Card.Scene.Cloud
	if cloud != patch.Card.Scene.Cloud || p.Card.Scene.Preset != "cloud" || !p.Card.Sticker.Enabled || len(p.Assets) != 0 || validateSceneCloud(cloud) != nil {
		t.Fatal("point data must travel with the scene without asset references")
	}
	packed, _ := base64.StdEncoding.DecodeString(cloud)
	const want = "\x00\x40\x80\x0a\x14\x1e\xff\xbf\x80\xff\x5a\x14"
	if string(packed) != want {
		t.Fatalf("normalized XYZ and exact RGB: got %x", packed)
	}
	link := path + ".ply"
	if err := os.Symlink("/dev/zero", link); err != nil {
		t.Fatal(err)
	}
	if _, err := studioCloud(id, link, false); err == nil {
		t.Fatal("accepted a symlink")
	}
	if err := os.WriteFile(path, make([]byte, (1<<20)+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := studioCloud(id, path, false); err == nil {
		t.Fatal("accepted oversize input")
	}
	p, _, err = studioLoad(id)
	if err != nil || p.Card.Scene.Cloud != cloud {
		t.Fatal("invalid import modified the scene")
	}
}

func TestStudioCloudBounds(t *testing.T) {
	for _, changed := range [][2]string{
		{"ascii", "binary_little_endian"}, {"2\nproperty", "4097\nproperty"}, {"vertex 2", "vertex 0"},
		{" 1 1 ", " NaN 1 "}, {" 1 1 ", " +Inf 1 "}, {" 255 ", " 256 "}, {" 10 ", " -1 "},
		{"float x", "float z"}, {"uchar red", "uchar alpha"}, {"end_header", "element face 1\nend_header"},
		{"end_header", "end_header\n0 1 2 3 4 5"}, {"0 0 -1 10 20 30\n", ""}, {"private", "\x00"},
	} {
		if _, err := studioPLY([]byte(strings.Replace(cloudFixture, changed[0], changed[1], 1))); err == nil {
			t.Errorf("accepted %q → %q", changed[0], changed[1])
		}
	}
	for _, input := range []string{"AAAA", "AAAAAAA=", "AAAA\r\nAA", "AAAAAAAA=", "AAAA!!!!", strings.Repeat("A", 4097*8)} {
		if validateSceneCloud(input) == nil {
			t.Errorf("accepted malformed cloud of length %d", len(input))
		}
	}
	data := "ply\nformat ascii 1.0\nelement vertex 4096\nproperty float x\nproperty float y\nproperty float z\nend_header\n" + strings.Repeat("1 1 1\n", 4096)
	cloud, err := studioPLY([]byte(data))
	if err != nil || len(cloud) != 4096*8 || validateSceneCloud(cloud) != nil {
		t.Fatalf("4096 coincident points: %v", err)
	}
}
