package mobile

import (
	"net/http"
	"strings"
)

func githubOrigin(origin string) string {
	for _, prefix := range []string{"git@github.com:", "ssh://git@github.com/", "https://github.com/"} {
		if path, ok := strings.CutPrefix(origin, prefix); ok {
			owner, name, _ := strings.Cut(strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git"), "/")
			return (forgeRepo{owner, name}).slug()
		}
	}
	return ""
}

func (s Service) ryoniRepos(w http.ResponseWriter, r *http.Request, st state, id string) {
	data, err := ryoniIndex(r.Context())
	if err != nil {
		ryoniOffline(w, ryoniUnavailable)
		return
	}
	owner := st.Keys[id]
	projects, _ := data.projects(owner)
	out := []projectRow{}
	for _, project := range projects {
		if project.Local || r.Context().Err() != nil {
			continue
		}
		cwd := data.projectPath(owner, project.ID)
		if cwd == "" {
			continue
		}
		slug := githubOrigin(s.output(r.Context(), "git", "-C", cwd, "--git-dir=.git", "config", "--local", "--get", "remote.origin.url"))
		if slug != "" {
			project.Name = slug
			out = append(out, project)
		}
	}
	s.ryoniResult(w, r, ryoniRight, map[string]any{"projects": out})
}
