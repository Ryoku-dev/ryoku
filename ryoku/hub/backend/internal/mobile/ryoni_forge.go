package mobile

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type forgeRepo struct{ Owner, Name string }

type ryoniForgePage struct {
	Repository forgeRepo
	Items      []ryoniForgeItem
	More       bool
	Total      int
}

type ryoniForgeItem struct {
	Repository                             forgeRepo
	Number, Comments                       int
	Title, State, Author, Updated, Body    string
	Labels                                 []struct{ Name string }
	Draft                                  bool
	Base, Head, ReviewDecision, MergeState string
	Additions, Deletions, ChangedFiles     int
	Checks                                 struct {
		State string
		Total int
	}
}

type ryoniForgeContent struct {
	Comments []struct{ ID, Author, Body, At string }
	Files    []struct {
		Name, Status, Patch  string
		Additions, Deletions int
	}
	Checks  []struct{ Name, Status, Result string }
	Commits []struct{ Sha, Author, Title, At string }
	More    bool
}

var forgeSlug = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,99}$`)

func (repo forgeRepo) slug() string {
	if !forgeSlug.MatchString(repo.Owner) || !forgeSlug.MatchString(repo.Name) {
		return ""
	}
	return repo.Owner + "/" + repo.Name
}

func forgeText(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return strings.ToValidUTF8(s[:limit], "") + "…"
}

func (item ryoniForgeItem) summary(kind string) map[string]any {
	var link string
	if slug := item.Repository.slug(); slug != "" {
		if kind == "pulls" {
			kind = "pull"
		}
		link = "https://github.com/" + slug + "/" + kind + "/" + strconv.Itoa(item.Number)
	}
	labels := []string{}
	for _, label := range item.Labels[:min(16, len(item.Labels))] {
		labels = append(labels, forgeText(label.Name, 160))
	}
	return map[string]any{
		"number": item.Number, "title": forgeText(item.Title, 1200), "state": forgeText(item.State, 16),
		"author": forgeText(item.Author, 100), "updated": forgeText(item.Updated, 40), "comments": item.Comments,
		"url": link, "labels": labels, "draft": item.Draft,
		"checks": forgeText(item.Checks.State, 16), "checkCount": item.Checks.Total, "review": forgeText(item.ReviewDecision, 40),
		"merge": forgeText(item.MergeState, 40), "head": forgeText(item.Head, 180), "base": forgeText(item.Base, 180),
		"additions": item.Additions, "deletions": item.Deletions, "changedFiles": item.ChangedFiles,
	}
}

func forgeRequest(r *http.Request) (map[string]any, bool) {
	kind, number := r.PathValue("kind"), r.PathValue("number")
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || kind != "issues" && kind != "pulls" {
		return nil, false
	}
	for key, values := range query {
		if len(values) != 1 || !(key == "page" || number == "" && (key == "state" || key == "q") || number != "" && (key == "repo" || key == "tab")) {
			return nil, false
		}
	}
	page := 1
	if query.Has("page") {
		page, err = strconv.Atoi(query.Get("page"))
		if err != nil || page < 1 || page > 100 {
			return nil, false
		}
	}
	if number != "" {
		n, err := strconv.ParseInt(number, 10, 32)
		if err != nil || n < 1 || strconv.FormatInt(n, 10) != number {
			return nil, false
		}
		tab := query.Get("tab")
		if tab == "" {
			tab = "conversation"
		}
		if tab != "conversation" && (kind != "pulls" || tab != "checks" && tab != "files" && tab != "commits") {
			return nil, false
		}
		op := map[string]any{"op": "forge-content", "kind": kind, "number": n, "tab": tab, "page": page}
		if query.Has("repo") {
			owner, name, _ := strings.Cut(query.Get("repo"), "/")
			slug := (forgeRepo{owner, name}).slug()
			if slug == "" {
				return nil, false
			}
			op["expectedRepository"] = "https://github.com/" + slug
		}
		return op, true
	}
	state, q := query.Get("state"), query.Get("q")
	switch state {
	case "":
		state = "open"
	case "open", "closed", "all":
	case "merged":
		if kind != "pulls" {
			return nil, false
		}
	default:
		return nil, false
	}
	if page > 34 || !utf8.ValidString(q) || utf8.RuneCountInString(q) > 130 || strings.IndexFunc(q, unicode.IsControl) >= 0 {
		return nil, false
	}
	return map[string]any{"op": "forge-list", "kind": kind, "state": state, "query": q, "page": page}, true
}

func (s Service) ryoniForge(w http.ResponseWriter, r *http.Request, st state, id string) {
	op, ok := forgeRequest(r)
	if !ok || !validID(r.PathValue("project")) {
		fail(w, 400, "Choose an issue or pull request.")
		return
	}
	snapshot, err := ryoniRPC(r.Context(), map[string]any{"op": "omp-chats"})
	if err != nil {
		fail(w, 503, "Open Ryoni on your computer and try again.")
		return
	}
	cwd := snapshot.projectPath(st.Keys[id], r.PathValue("project"))
	if cwd == "" {
		fail(w, 404, "Choose a project in Ryoni.")
		return
	}
	op["cwd"] = cwd
	run := func(request map[string]any) *ryoniSnapshot {
		if !s.ryoniStillAllowed(r, ryoniAccess) {
			fail(w, 403, "Sharing paused")
			return nil
		}
		reply, err := ryoniRPC(r.Context(), request)
		if err != nil || reply.ForgeError != "" {
			fail(w, 503, "Check this project's GitHub connection in Ryoni.")
			return nil
		}
		return reply
	}
	kind := r.PathValue("kind")
	if number, detail := op["number"].(int64); detail {
		expected, _ := op["expectedRepository"].(string)
		if expected == "" {
			if slug := githubOrigin(s.output(r.Context(), "git", "-C", cwd, "--git-dir=.git", "config", "--local", "--get", "remote.origin.url")); slug != "" {
				expected = "https://github.com/" + slug
			}
			op["expectedRepository"] = expected
		}
		response := run(map[string]any{"op": "forge-detail", "kind": kind, "number": number, "cwd": cwd, "expectedRepository": expected})
		if response == nil {
			return
		}
		item := response.ForgeDetail
		if item == nil || int64(item.Number) != number || expected != "" && !strings.EqualFold("https://github.com/"+item.Repository.slug(), expected) {
			fail(w, 404, "This item is no longer available.")
			return
		}
		if !s.ryoniStillAllowed(r, ryoniAccess) {
			fail(w, 403, "Sharing paused")
			return
		}
		data := map[string]any{"item": item.summary(kind), "repository": item.Repository.slug(), "body": forgeText(item.Body, 64000)}
		replies, err := ryoniRPC(r.Context(), op)
		if err != nil || replies.ForgeError != "" || replies.ForgeContent == nil || len(replies.ForgeContent.Comments) > 90 {
			data["comments"], data["commentsError"], data["more"] = []string{}, "Couldn’t load this page.", false
			s.ryoniResult(w, r, ryoniAccess, data)
			return
		}
		content := replies.ForgeContent
		// Even after JSON escaping, fit all three comment streams in Android's 2 MiB reader.
		limit := min(32000, 216000/max(1, len(content.Comments)))
		comments := make([]map[string]string, 0, len(content.Comments))
		for _, c := range content.Comments {
			comments = append(comments, map[string]string{"id": forgeText(c.ID, 80), "author": forgeText(c.Author, 100),
				"body": forgeText(c.Body, limit), "at": forgeText(c.At, 40)})
		}
		switch op["tab"] {
		case "files":
			for _, file := range content.Files[:min(100, len(content.Files))] {
				comments = append(comments, map[string]string{"id": forgeText(file.Name, 512), "author": forgeText(file.Name, 512), "at": forgeText(file.Status, 32) + "  +" + strconv.Itoa(file.Additions) + "  −" + strconv.Itoa(file.Deletions), "body": forgeText(file.Patch, min(20000, 180000/max(1, len(content.Files))))})
			}
		case "checks":
			for _, check := range content.Checks[:min(100, len(content.Checks))] {
				comments = append(comments, map[string]string{"id": strconv.Itoa(len(comments)), "author": forgeText(check.Name, 240), "body": strings.TrimSpace(forgeText(check.Status+" "+check.Result, 120))})
			}
		case "commits":
			for _, commit := range content.Commits[:min(100, len(content.Commits))] {
				comments = append(comments, map[string]string{"id": forgeText(commit.Sha, 40), "author": forgeText(commit.Author, 100), "at": forgeText(commit.At, 40), "body": forgeText(commit.Sha, 7) + "  " + forgeText(commit.Title, 600)})
			}
		}
		data["comments"], data["more"] = comments, content.More
		s.ryoniResult(w, r, ryoniAccess, data)
		return
	}
	response := run(op)
	if response == nil {
		return
	}
	page := response.ForgePage
	if page == nil || len(page.Items) > 30 {
		fail(w, 502, "Couldn’t load this project.")
		return
	}
	items := make([]map[string]any, 0, len(page.Items))
	for _, row := range page.Items {
		items = append(items, row.summary(kind))
	}
	s.ryoniResult(w, r, ryoniAccess, map[string]any{"repository": page.Repository.slug(), "items": items, "more": page.More, "total": page.Total})
}
