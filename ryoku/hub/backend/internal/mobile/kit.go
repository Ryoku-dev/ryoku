package mobile

import (
	"context"
	"net/http"
	"os/exec"
	"time"
)

func downloads(p permissions) bool { return p.Downloads }
func bots(p permissions) bool      { return p.Bots || p.Ryoni }

func (s Service) kitRoutes(secure func(string, access, endpoint), unlocked, ryoni func(endpoint) endpoint) {
	secure("GET /v1/ryoni", ryoniRight, ryoni(s.ryoniHome))
	secure("GET /v1/ryoni/usage", ryoniRight, ryoni(s.ryoniUsage))
	secure("GET /v1/ryoni/engines", ryoniRight, ryoni(s.ryoniEngines))
	secure("GET /v1/ryoni/repos", ryoniRight, ryoni(s.ryoniRepos))
	secure("GET /v1/ryoni/projects/{project}/files", plain(projectFiles), unlocked(s.ryoniFiles))
	secure("GET /v1/ryoni/projects/{project}/files/{file}", plain(projectFiles), unlocked(s.ryoniFiles))
	secure("POST /v1/ryoni/bots/{bot}", ryoniRight, ryoni(s.ryoniControl))
	secure("POST /v1/ryoni/tasks/{task}", ryoniRight, ryoni(s.once(s.ryoniControl)))
	secure("GET /v1/ryoni/threads/{thread}", ryoniRight, ryoni(s.ryoniChat))
	secure("GET /v1/ryoni/threads/{thread}/models", ryoniRight, ryoni(s.ryoniModels))
	secure("POST /v1/ryoni/threads/{thread}", ryoniRight, ryoni(s.once(s.ryoniChat)))
	secure("GET /v1/ryoni/threads/{thread}/changes", changesRight, ryoni(s.ryoniChanges))
	secure("GET /v1/ryoni/threads/{thread}/changes/{file}", changesRight, ryoni(s.ryoniChangeFile))
	secure("POST /v1/ryoni/threads/{thread}/changes", reviewsRight, ryoni(s.once(s.ryoniChangeAction)))
	secure("POST /v1/ryoni/projects/{project}", ryoniRight, ryoni(s.once(s.ryoniNew)))
	secure("GET /v1/ryoni/trash", ryoniRight, ryoni(s.ryoniTrash))
	secure("POST /v1/ryoni/trash/{thread}", ryoniRight, ryoni(s.ryoniTrashAction))
	secure("GET /v1/ryoni/projects/{project}/{kind}", ryoniRight, ryoni(s.ryoniForge))
	secure("GET /v1/ryoni/projects/{project}/{kind}/{number}", ryoniRight, ryoni(s.ryoniForge))
	secure("POST /v1/ryoni/review/{decision}", reviewsRight, ryoni(s.ryoniDecision))
	secure("GET /v1/kit/downloads", plain(downloads), unlocked(s.kitDownloads))
	secure("GET /v1/kit/downloads/{job}/file", plain(downloadFiles), unlocked(s.kitDownloadFile))
	secure("POST /v1/kit/downloads", plain(downloads), unlocked(s.kitAdd))
	secure("POST /v1/kit/downloads/{job}", plain(downloads), unlocked(s.kitPause))
	secure("GET /v1/kit/bots", botsRight, ryoni(s.kitBots))
	secure("GET /v1/kit/bots/{bot}", botsRight, ryoni(s.kitBots))
	secure("POST /v1/kit/bots/{bot}", botsRight, ryoni(s.kitBots))
}

func ensureKit(ctx context.Context, command string) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, command, "ensure").Run()
}

func kitID(owner, kind, id string) string {
	return hash(owner + "\x00" + kind + "\x00" + id)[:32]
}

func (s Service) kitResult(w http.ResponseWriter, r *http.Request, allowed func(permissions) bool, data any) {
	if !s.stillAllowed(r, allowed) {
		fail(w, 403, "Sharing paused")
		return
	}
	send(w, 200, data)
}

// access is one Ryoni right: what the phone must still have to finish a request, the
// sentence it hears when that right is gone, the code that says so, and whether the route
// also needs Ryoni itself.
type access struct {
	may   func(permissions) bool
	off   string
	code  string
	ryoni bool
}

const offFeature = "Sharing is off for this feature"

// offUnavailable is the answer when the bridge cannot tell what the phone is allowed.
const offUnavailable = "Sharing unavailable"

// plain is a route whose only news is that one feature is off: today's words, no code.
func plain(allowed func(permissions) bool) access {
	return access{allowed, offFeature, "", false}
}

// denied says this phone has no Ryoni right any more, which is the one refusal that makes it
// drop what it saved. Turning approvals off is not that, so it gets its own code.
const approvalsOff = "Turn on Ryoni approvals for this phone first."

var (
	ryoniRight   = access{ryoniAccess, "Ryoni paused", "denied", true}
	reviewsRight = access{ryoniReview, approvalsOff, "approvals", true}
	botsRight    = access{bots, "Bots paused", "", false}
)

// gone is the refusal for a phone that no longer has the right. A route that needs Ryoni
// says Ryoni is off first: that is the answer which makes a phone drop the chats it saved,
// and it is the true one. Losing only approvals must not look like that.
func (right access) gone(p permissions) access {
	if right.ryoni && !p.Ryoni {
		return ryoniRight
	}
	return right
}

// lateAccess answers a request that was allowed when it started and has to be checked
// again after the engine call. The two reasons it can fail are not the same news: a
// phone that lost its Ryoni right deletes the chats it saved, and a PC that locked while
// the phone was reading must not look like that. So the lock gets its own answer, and
// the grants are read after the lock query, which is how a grant taken away during that
// query still stops the request.
func (s Service) lateAccess(w http.ResponseWriter, r *http.Request, right access) bool {
	mode := s.output(r.Context(), "ryoku-shell", "lock", "status")
	st, err := s.read()
	id := st.authorized(r)
	if err != nil || r.Context().Err() != nil {
		// Not being able to read the state says nothing about this phone's rights, so it must
		// not arrive as the answer that makes the phone forget them.
		failCode(w, 503, offUnavailable, "offline")
		return false
	}
	if id == "" {
		fail(w, 401, "Pair this phone again")
		return false
	}
	p := st.forPhone(id)
	switch {
	case !right.may(p):
		refused := right.gone(p)
		failCode(w, 403, refused.off, refused.code)
	case mode != "unlocked" && !p.RyoniLocked:
		failCode(w, 403, "Unlock your desktop first", "locked")
	default:
		return true
	}
	return false
}

// ryoniResult answers a Ryoni or bot route, which may also run while locked.
func (s Service) ryoniResult(w http.ResponseWriter, r *http.Request, right access, data any) {
	if !s.lateAccess(w, r, right) {
		if rec, ok := w.(*recorder); ok {
			rec.replay(200, data)
		}
		return
	}
	send(w, 200, data)
}
