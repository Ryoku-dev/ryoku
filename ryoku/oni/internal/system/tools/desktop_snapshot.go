package tools

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The snapshot store keeps the states onid answered recently, so a later
// request can name an element by its index. Indexes are stable: an element
// keeps its index across reads of the same window while its child-index path
// and role stay the same, and a new element gets a number no other element
// of that window had. The store and the tree diff follow Orca's computer-use
// sidecar (main/computer-sidecar.js, github.com/stablyai/orca, MIT): the last
// 32 states for two minutes, and a diff only when it is at most half the
// size of the whole tree.
const (
	snapshotLimit = 32
	snapshotTTL   = 2 * time.Minute
	// diffShare is the largest size of a diff, as a share of the whole tree,
	// worth sending instead of the tree.
	diffShare = 0.5
)

type snapKey struct {
	pid    int
	window int
}

// snapElement is one element of a recorded state. Frame is window-local:
// measured from the top left of the window the window manager knows.
type snapElement struct {
	Index   int
	Parent  int // index of the element above it, -1 at the top
	Path    []int
	Depth   int
	Role    string
	Name    string
	ID      string
	Value   string
	States  []string
	Actions []string
	Frame   *helperRect
	Line    string // the tree line without its indent
}

type snapshot struct {
	ID       string
	Owner    string // the requester's session; a diff compares only its own reads
	Query    string // the --app text the state was read with
	App      helperAppInfo
	Window   helperWindow
	At       time.Time
	Elements []snapElement
	Lines    []string
	// Whole is true for a read of the whole window, which is what a diff
	// compares; a query or a subtree read is not.
	Whole      bool
	Truncation desktopTruncation
	Focused    string
	Selected   string
}

type indexMap struct {
	next  int
	byKey map[string]int
	used  time.Time
}

type snapStore struct {
	mu      sync.Mutex
	seq     int
	snaps   []*snapshot
	indexes map[snapKey]*indexMap
	now     func() time.Time
}

var desktopSnapshots = newSnapStore()

func newSnapStore() *snapStore {
	return &snapStore{indexes: map[snapKey]*indexMap{}, now: time.Now}
}

func (s *snapStore) pruneLocked(now time.Time) {
	kept := s.snaps[:0]
	for _, snap := range s.snaps {
		if now.Sub(snap.At) <= snapshotTTL {
			kept = append(kept, snap)
		}
	}
	s.snaps = kept
	for key, m := range s.indexes {
		if now.Sub(m.used) > snapshotTTL {
			delete(s.indexes, key)
		}
	}
}

// contentOffset is where the window the window manager knows starts inside
// the accessible frame of the window.
func contentOffset(w helperWindow) (x, y float64) {
	if w.Content != nil && w.Content.Width > 0 && w.Content.Height > 0 {
		return w.Content.X, w.Content.Y
	}
	return 0, 0
}

// contentSize is the size of the window the window manager knows, as far
// as accessibility can tell.
func contentSize(w helperWindow) (float64, float64) {
	if w.Content != nil && w.Content.Width > 0 && w.Content.Height > 0 {
		return w.Content.Width, w.Content.Height
	}
	if w.Size != nil {
		return w.Size.Width, w.Size.Height
	}
	return 0, 0
}

// record stores a state read for owner with query (the --app text) and
// gives every element its index. whole says the read covered the whole
// window.
func (s *snapStore) record(owner, query string, st helperState, whole bool) *snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.pruneLocked(now)
	key := snapKey{st.App.Pid, st.Window.Index}
	m := s.indexes[key]
	if m == nil {
		m = &indexMap{byKey: map[string]int{}}
		s.indexes[key] = m
	}
	m.used = now
	s.seq++
	snap := &snapshot{
		ID:         "s" + strconv.Itoa(s.seq),
		Owner:      owner,
		Query:      query,
		App:        st.App,
		Window:     st.Window,
		At:         now,
		Whole:      whole,
		Truncation: st.Truncation,
	}
	if st.Focused != nil {
		snap.Focused = *st.Focused
	}
	if st.SelectedText != nil {
		snap.Selected = *st.SelectedText
	}
	ox, oy := contentOffset(st.Window)
	var parents []int // index of the element at each depth
	seen := map[int]bool{}
	for _, item := range st.Items {
		indent := strings.Repeat("\t", max(0, item.Depth))
		if item.Path == nil {
			switch {
			case item.More > 0:
				snap.Lines = append(snap.Lines, indent+fmt.Sprintf("... %d more not shown (state limit); read their parent with --element", item.More))
			case item.TabsOmitted > 0:
				snap.Lines = append(snap.Lines, indent+fmt.Sprintf("... %d browser tabs that are not selected omitted", item.TabsOmitted))
			}
			continue
		}
		k := pathKey(item.Path) + "\x00" + item.Role
		index, ok := m.byKey[k]
		if !ok || seen[index] {
			index = m.next
			m.next++
			m.byKey[k] = index
		}
		seen[index] = true
		if item.Depth < len(parents) {
			parents = parents[:item.Depth]
		}
		parent := -1
		if len(parents) > 0 {
			parent = parents[len(parents)-1]
		}
		for len(parents) < item.Depth {
			parents = append(parents, parent)
		}
		parents = append(parents, index)
		var frame *helperRect
		if item.Frame != nil {
			frame = &helperRect{X: item.Frame.X - ox, Y: item.Frame.Y - oy, Width: item.Frame.Width, Height: item.Frame.Height}
		}
		line := strconv.Itoa(index) + " " + item.Text
		snap.Elements = append(snap.Elements, snapElement{
			Index: index, Parent: parent, Path: item.Path, Depth: item.Depth, Role: item.Role, Name: item.Name,
			ID: item.ID, Value: item.Value, States: item.States, Actions: item.Actions, Frame: frame, Line: line,
		})
		snap.Lines = append(snap.Lines, indent+line)
	}
	s.snaps = append(s.snaps, snap)
	if len(s.snaps) > snapshotLimit {
		s.snaps = s.snaps[len(s.snaps)-snapshotLimit:]
	}
	return snap
}

func pathKey(path []int) string {
	parts := make([]string, len(path))
	for i, p := range path {
		parts[i] = strconv.Itoa(p)
	}
	return strings.Join(parts, ".")
}

// sameApp reports whether a state read with one --app text answers another.
func (snap *snapshot) sameApp(query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	return q == strings.ToLower(strings.TrimSpace(snap.Query)) || q == strings.ToLower(snap.App.Name) ||
		q == "pid:"+strconv.Itoa(snap.App.Pid)
}

// lookup finds element index in the newest recent state of the app, in
// window when one is given.
func (s *snapStore) lookup(query string, window *int, index int) (*snapshot, snapElement, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(s.now())
	for i := len(s.snaps) - 1; i >= 0; i-- {
		snap := s.snaps[i]
		if !snap.sameApp(query) || (window != nil && *window != snap.Window.Index) {
			continue
		}
		for _, e := range snap.Elements {
			if e.Index == index {
				return snap, e, true
			}
		}
	}
	return nil, snapElement{}, false
}

// previous is the newest whole read of the same window before snap.
func (s *snapStore) previous(snap *snapshot) *snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.snaps) - 1; i >= 0; i-- {
		p := s.snaps[i]
		if snapOrder(p) >= snapOrder(snap) || !p.Whole || p.Owner != snap.Owner || p.App.Pid != snap.App.Pid || p.Window.Index != snap.Window.Index {
			continue
		}
		return p
	}
	return nil
}

// byID is a recent state by its id, or nil.
func (s *snapStore) byID(id string) *snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, snap := range s.snaps {
		if snap.ID == id {
			return snap
		}
	}
	return nil
}

type ownerKey struct{}

// withDesktopOwner marks ctx as a request from session, whose reads a diff
// may compare.
func withDesktopOwner(ctx context.Context, session string) context.Context {
	return context.WithValue(ctx, ownerKey{}, session)
}

func desktopOwner(ctx context.Context) string {
	s, _ := ctx.Value(ownerKey{}).(string)
	return s
}

func snapOrder(snap *snapshot) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(snap.ID, "s"))
	return n
}

// treeDiff describes next against prev when every element of next was in
// prev at the same depth under the same parent and in the same order, so
// the reader can patch the tree it has: "~ line" for a changed element and
// "- a-b" for indexes no longer there. Additions, moves and cut trees give
// no diff.
func treeDiff(prev, next *snapshot) (string, bool) {
	if prev == nil || next == nil || !prev.Whole || !next.Whole || prev.Truncation.Truncated || next.Truncation.Truncated {
		return "", false
	}
	if len(prev.Lines) != len(prev.Elements) || len(next.Lines) != len(next.Elements) {
		return "", false
	}
	old := make(map[int]int, len(prev.Elements))
	for i, e := range prev.Elements {
		old[e.Index] = i
	}
	present := make(map[int]bool, len(next.Elements))
	last := -1
	var changes []string
	for _, e := range next.Elements {
		i, ok := old[e.Index]
		if !ok || i <= last {
			return "", false
		}
		was := prev.Elements[i]
		if was.Depth != e.Depth || was.Parent != e.Parent {
			return "", false
		}
		last = i
		present[e.Index] = true
		if was.Line != e.Line {
			changes = append(changes, "~ "+e.Line)
		}
	}
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		a, b := prev.Elements[start].Index, prev.Elements[end].Index
		if a == b {
			changes = append(changes, "- "+strconv.Itoa(a))
		} else {
			changes = append(changes, "- "+strconv.Itoa(a)+"-"+strconv.Itoa(b))
		}
		start = -1
	}
	for i, e := range prev.Elements {
		if present[e.Index] {
			flush(i - 1)
			continue
		}
		if start < 0 {
			start = i
		}
	}
	flush(len(prev.Elements) - 1)
	if len(changes) == 0 {
		return "No change in the accessibility tree since the last state.", true
	}
	return "Changes since the last state (~ changed, - removed); every other element is as it was and keeps its index.\n" + strings.Join(changes, "\n"), true
}

// desktopStateView is a state as the caller reads it. Coordinates are
// window-local, in the window manager's logical pixels.
type desktopStateView struct {
	Snapshot     string            `json:"snapshot"`
	App          helperAppInfo     `json:"app"`
	Window       desktopWindowView `json:"window"`
	Coordinates  string            `json:"coordinates"`
	Tree         string            `json:"tree"`
	Changes      bool              `json:"changes,omitempty"`
	Elements     int               `json:"elements"`
	Focused      string            `json:"focused,omitempty"`
	SelectedText string            `json:"selectedText,omitempty"`
	Truncation   desktopTruncation `json:"truncation"`
}

type desktopWindowView struct {
	Index   int    `json:"index"`
	Title   string `json:"title"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Active  bool   `json:"active"`
	Showing bool   `json:"showing"`
}

// view renders snap for the caller. frames adds every element's frame to
// its line; diff sends only the changes since the last whole read when they
// are short enough.
func (s *snapStore) view(snap *snapshot, frames, diff bool) *desktopStateView {
	w, h := contentSize(snap.Window)
	v := &desktopStateView{
		Snapshot:    snap.ID,
		App:         snap.App,
		Window:      desktopWindowView{Index: snap.Window.Index, Title: snap.Window.Title, Width: int(math.Round(w)), Height: int(math.Round(h)), Active: snap.Window.Active, Showing: snap.Window.Showing},
		Coordinates: "window",
		Elements:    len(snap.Elements),
		Focused:     snap.Focused,
		Truncation:  snap.Truncation,
	}
	if snap.Selected != "" {
		v.SelectedText = snap.Selected
	}
	full := snap.text(frames)
	v.Tree = full
	if diff {
		if text, ok := treeDiff(s.previous(snap), snap); ok && float64(len(text)) <= diffShare*float64(len(full)) {
			v.Tree, v.Changes = text, true
		}
	}
	return v
}

func (snap *snapshot) text(frames bool) string {
	if !frames {
		return strings.Join(snap.Lines, "\n")
	}
	lines := make([]string, 0, len(snap.Lines))
	e := 0
	for _, line := range snap.Lines {
		trimmed := strings.TrimLeft(line, "\t")
		if e < len(snap.Elements) && trimmed == snap.Elements[e].Line {
			if f := snap.Elements[e].Frame; f != nil {
				line += fmt.Sprintf(" @%d,%d %dx%d", int(math.Round(f.X)), int(math.Round(f.Y)), int(math.Round(f.Width)), int(math.Round(f.Height)))
			}
			e++
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
