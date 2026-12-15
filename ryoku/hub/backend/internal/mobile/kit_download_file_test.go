package mobile

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKitDownloadFromPhone(t *testing.T) {
	f, other := kitFixture(t)
	token, phone := f.pair()
	f.command("allow", "downloads", "on")
	dir := t.TempDir()
	const name, contents = "Ryoku.apk", "package bytes"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	job := map[string]any{"id": "on-pc", "name": name, "state": "done", "dir": dir, "path": path, "size": len(contents), "done": len(contents), "finished": time.Now().UTC().Format(time.RFC3339)}
	sock, err := net.Listen("unix", filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "ryoget.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer sock.Close()
	go func() {
		for {
			conn, err := sock.Accept()
			if err != nil {
				return
			}
			var req struct{ Method string }
			if json.NewDecoder(conn).Decode(&req) == nil {
				var result any = job
				if req.Method == "hello" {
					result = map[string]any{"tasks": []any{job}}
				}
				json.NewEncoder(conn).Encode(map[string]any{"id": 1, "result": result})
			}
			conn.Close()
		}
	}()
	list := func(key string) kitDownload {
		t.Helper()
		var result struct{ Downloads []kitDownload }
		raw := f.expect(200, key, "GET", "kit/downloads", "")
		if strings.Contains(raw, dir) || strings.Contains(raw, "on-pc") || json.Unmarshal([]byte(raw), &result) != nil || len(result.Downloads) != 1 {
			t.Fatalf("unexpected list: %s", raw)
		}
		return result.Downloads[0]
	}
	if list(token).File != nil {
		t.Fatal("a desktop download was made available without a request")
	}
	raw := f.expect(200, token, "POST", "kit/downloads", `{"url":"https://1.1.1.1/Ryoku.apk"}`)
	owner := list(token)
	if !validID(owner.ID) || !strings.Contains(raw, owner.ID) || owner.File == nil || !validID(owner.File.ID) || owner.File.Name != name || owner.File.Size != int64(len(contents)) {
		t.Fatalf("missing file for the requesting phone: %s %+v", raw, owner)
	}
	file := "kit/downloads/" + owner.File.ID + "/file"
	if list(other).File != nil {
		t.Fatal("another phone saw the download offer")
	}
	f.expect(404, other, "GET", file, "")
	f.expect(404, token, "GET", "kit/downloads/"+owner.ID+"/file", "")
	f.expect(401, "", "GET", file, "")
	f.expect(405, token, "DELETE", file, "")
	for _, access := range []string{"files", "downloads"} {
		f.command("allow", access, "off")
		f.expect(403, token, "GET", file, "")
		if access == "files" && list(token).File != nil {
			t.Fatal("disabled file sharing advertised a file")
		}
		f.command("allow", access, "on")
	}
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "GET", file, "")
	t.Setenv("LOCK", "unlocked")
	if got := f.expect(200, token, "GET", file, ""); got != contents {
		t.Fatal("file transfer changed the bytes")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != contents {
		t.Fatal("original missing or changed", err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".old", path); err != nil {
		t.Fatal(err)
	}
	if list(token).File != nil {
		t.Fatal("a symlink was advertised")
	}
	f.expect(404, token, "GET", file, "")
	if err := replaceFile(path, []byte(strings.Repeat("X", len(contents))), 0600); err != nil {
		t.Fatal(err)
	}
	f.expect(404, token, "GET", file, "")
	f.command("revoke", phone)
	if st, err := f.read(); err != nil || len(st.DownloadJobs) != 0 {
		t.Fatal("revoked download offers remained in state", err)
	}
	f.expect(401, token, "GET", file, "")
}

func TestKitDownloadRequiresCompletedRegularFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Guide.txt")
	if err := os.WriteFile(path, []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	job := desktopJob{ID: "job", Name: "Guide.txt", Dir: dir, Path: path, Size: 4, Done: 4, State: "done", Finished: time.Now().UTC().Format(time.RFC3339)}
	st := state{permissions: permissions{Downloads: true, Files: true}, Keys: map[string]string{"a": "phone"}, DownloadJobs: map[string][]string{"a": {kitID("phone", "job", job.ID)}}}
	for reason, change := range map[string]func(*desktopJob){
		"active":              func(j *desktopJob) { j.State = "active" },
		"oversized":           func(j *desktopJob) { j.Size, j.Done = maxFile+1, maxFile+1 },
		"incomplete":          func(j *desktopJob) { j.Done-- },
		"file changed":        func(j *desktopJob) { j.Size, j.Done = 3, 3 },
		"modified later":      func(j *desktopJob) { j.Finished = time.Unix(0, 0).UTC().Format(time.RFC3339) },
		"different directory": func(j *desktopJob) { j.Dir = filepath.Dir(j.Dir) },
		"parent":              func(j *desktopJob) { j.Dir = filepath.Join(dir, "child"); j.Name = "../Guide.txt" },
		"directory":           func(j *desktopJob) { j.Name = filepath.Base(dir); j.Dir = filepath.Dir(dir); j.Path = dir },
	} {
		invalid := job
		change(&invalid)
		if f, _ := st.downloadOffer("a", invalid); f != nil {
			f.Close()
			t.Error("accepted", reason)
		}
	}
}
