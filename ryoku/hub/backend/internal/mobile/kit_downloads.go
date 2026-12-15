package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

const downloadUnavailable = "Open Downloads in Super + K on your computer and try again."

type kitDownload struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	Size  int64  `json:"size"`
	Done  int64  `json:"done"`
	Speed int64  `json:"speed"`
}

func ryoget(ctx context.Context, method string, params, result any) error {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(dir) {
		return errors.New("no desktop session")
	}
	socket := filepath.Join(dir, "ryoget.sock")
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var dial net.Dialer
	conn, err := dial.DialContext(ctx, "unix", socket)
	if err != nil {
		if err = ensureKit(ctx, "ryoget"); err != nil {
			return err
		}
		conn, err = dial.DialContext(ctx, "unix", socket)
		if err != nil {
			return err
		}
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := json.NewEncoder(conn).Encode(map[string]any{"id": 1, "method": method, "params": params}); err != nil {
		return err
	}
	var reply struct {
		ID     int
		Result json.RawMessage
		Error  *struct{ Code string }
	}
	if err := json.NewDecoder(io.LimitReader(conn, 16<<20)).Decode(&reply); err != nil {
		return err
	}
	if reply.ID != 1 || reply.Error != nil || len(reply.Result) == 0 {
		return errors.New("ryoget declined the request")
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(reply.Result, result)
}

type desktopJob struct {
	ID, Title, Name, State, Created string
	Size, Done, Speed               int64
}

func downloadList(ctx context.Context) ([]kitDownload, error) {
	var snapshot struct{ Tasks []desktopJob }
	if err := ryoget(ctx, "hello", map[string]any{"client": "hub", "version": 1}, &snapshot); err != nil {
		return nil, err
	}
	tasks := snapshot.Tasks
	rank := func(state string) int {
		switch state {
		case "active", "resolving", "merging", "seeding":
			return 0
		case "queued", "paused":
			return 1
		default:
			return 2
		}
	}
	slices.SortStableFunc(tasks, func(i, j desktopJob) int {
		if n := rank(i.State) - rank(j.State); n != 0 {
			return n
		}
		return strings.Compare(j.Created, i.Created)
	})
	out := make([]kitDownload, 0, min(80, len(tasks)))
	for _, t := range tasks {
		if t.ID == "" {
			continue
		}
		name := musicLabel(t.Name, musicLabel(t.Title, "Download"))
		out = append(out, kitDownload{t.ID, name, t.State, t.Size, t.Done, t.Speed})
		if len(out) == 80 {
			break
		}
	}
	return out, nil
}

func (s Service) kitDownloads(w http.ResponseWriter, r *http.Request, st state, id string) {
	tasks, err := downloadList(r.Context())
	if err != nil {
		fail(w, 503, downloadUnavailable)
		return
	}
	for i := range tasks {
		tasks[i].ID = kitID(st.Keys[id], "job", tasks[i].ID)
	}
	s.kitResult(w, r, downloads, map[string]any{"downloads": tasks})
}

func publicDownloadURL(ctx context.Context, raw string) bool {
	if raw == "" || len(raw) > 4096 || strings.IndexFunc(raw, unicode.IsSpace) >= 0 || strings.Contains(raw, "\\") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".ts.net") {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(addresses) == 0 {
		return false
	}
	for _, ip := range addresses {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || tailnet.Contains(ip) || netip.MustParsePrefix("0.0.0.0/8").Contains(ip) || netip.MustParsePrefix("240.0.0.0/4").Contains(ip) {
			return false
		}
	}
	return true
}

func (s Service) kitAdd(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	var body struct{ URL string }
	if !decode(w, r, 8192, &body) {
		return
	}
	if !publicDownloadURL(r.Context(), body.URL) {
		fail(w, 400, "Use a public HTTPS link that your computer can reach.")
		return
	}
	if !s.stillAllowed(r, downloads) {
		fail(w, 403, "Downloads paused")
		return
	}
	if err := ryoget(r.Context(), "add", map[string]string{"url": body.URL}, nil); err != nil {
		fail(w, 503, "Ryoget couldn’t queue this link. Check Downloads in Super + K.")
		return
	}
	send(w, 200, struct{}{})
}

func (s Service) kitPause(w http.ResponseWriter, r *http.Request, st state, id string) {
	var body struct{ Action string }
	if !decode(w, r, 256, &body) {
		return
	}
	if body.Action != "pause" && body.Action != "resume" {
		fail(w, 400, "Choose pause or resume.")
		return
	}
	tasks, err := downloadList(r.Context())
	if err != nil {
		fail(w, 503, downloadUnavailable)
		return
	}
	for _, task := range tasks {
		if kitID(st.Keys[id], "job", task.ID) != r.PathValue("job") {
			continue
		}
		if !s.stillAllowed(r, downloads) {
			fail(w, 403, "Downloads paused")
			return
		}
		if err := ryoget(r.Context(), body.Action, map[string]string{"id": task.ID}, nil); err != nil {
			fail(w, 409, "This download changed. Refresh the list.")
			return
		}
		send(w, 200, struct{}{})
		return
	}
	fail(w, 404, "Refresh to see the current queue.")
}
