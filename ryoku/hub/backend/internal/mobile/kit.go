package mobile

import (
	"context"
	"net/http"
	"os/exec"
	"time"
)

func downloads(p permissions) bool { return p.Downloads }
func bots(p permissions) bool      { return p.Bots || p.Ryoni }

func (s Service) kitRoutes(secure func(string, func(permissions) bool, endpoint), unlocked, ryoni func(endpoint) endpoint) {
	secure("GET /v1/ryoni", ryoniAccess, ryoni(s.ryoniHome))
	secure("GET /v1/ryoni/usage", ryoniAccess, ryoni(s.ryoniUsage))
	secure("GET /v1/ryoni/engines", ryoniAccess, ryoni(s.ryoniEngines))
	secure("GET /v1/ryoni/repos", ryoniAccess, ryoni(s.ryoniRepos))
	secure("GET /v1/ryoni/projects/{project}/files", projectFiles, unlocked(s.ryoniFiles))
	secure("GET /v1/ryoni/projects/{project}/files/{file}", projectFiles, unlocked(s.ryoniFiles))
	secure("POST /v1/ryoni/bots/{bot}", ryoniAccess, ryoni(s.ryoniControl))
	secure("POST /v1/ryoni/tasks/{task}", ryoniAccess, ryoni(s.ryoniControl))
	secure("GET /v1/ryoni/threads/{thread}", ryoniAccess, ryoni(s.ryoniChat))
	secure("GET /v1/ryoni/threads/{thread}/models", ryoniAccess, ryoni(s.ryoniModels))
	secure("POST /v1/ryoni/threads/{thread}", ryoniAccess, ryoni(s.ryoniChat))
	secure("POST /v1/ryoni/projects/{project}", ryoniAccess, ryoni(s.ryoniNew))
	secure("GET /v1/ryoni/projects/{project}/{kind}", ryoniAccess, ryoni(s.ryoniForge))
	secure("GET /v1/ryoni/projects/{project}/{kind}/{number}", ryoniAccess, ryoni(s.ryoniForge))
	secure("POST /v1/ryoni/review/{decision}", ryoniReview, ryoni(s.ryoniDecision))
	secure("GET /v1/kit/downloads", downloads, unlocked(s.kitDownloads))
	secure("GET /v1/kit/downloads/{job}/file", downloadFiles, unlocked(s.kitDownloadFile))
	secure("POST /v1/kit/downloads", downloads, unlocked(s.kitAdd))
	secure("POST /v1/kit/downloads/{job}", downloads, unlocked(s.kitPause))
	secure("GET /v1/kit/bots", bots, ryoni(s.kitBots))
	secure("GET /v1/kit/bots/{bot}", bots, ryoni(s.kitBots))
	secure("POST /v1/kit/bots/{bot}", bots, ryoni(s.kitBots))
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

// ryoniResult answers a Ryoni or bot route, which may also run while locked.
func (s Service) ryoniResult(w http.ResponseWriter, r *http.Request, allowed func(permissions) bool, data any) {
	if !s.ryoniStillAllowed(r, allowed) {
		failCode(w, 403, "Sharing paused", "denied")
		return
	}
	send(w, 200, data)
}
