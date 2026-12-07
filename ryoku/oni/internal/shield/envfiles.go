package shield

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The search for .env files when a session starts is bounded, so a huge
// workspace cannot hold up the start.
const (
	envWalkDepth = 6
	envWalkDirs  = 5000
)

// envWalkSkip are directories that hold dependencies, build output or
// history rather than the user's own configuration.
var envWalkSkip = []string{".git", "node_modules", "vendor", "target", "dist", "build"}

// envWalkNote is the note a run carries when the search stopped early.
const envWalkNote = "The workspace is too large for the shield to check all of it for .env files when a session starts, so a .env file deep inside it may stay readable."

// envFiles finds the .env and .env.* files in workspace, breadth first,
// reading at most maxDirs directories no deeper than maxDepth below it and
// never following a link to a directory. A link named like a .env file to a
// regular file is listed too, so what it leads to is hidden. complete is
// false when the search stopped early.
func envFiles(workspace string, maxDepth, maxDirs int) (files []string, complete bool) {
	type dir struct {
		path  string
		depth int
	}
	queue := []dir{{workspace, 0}}
	complete = true
	for read := 0; len(queue) > 0; read++ {
		if read == maxDirs {
			return files, false
		}
		d := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(d.path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			path := filepath.Join(d.path, name)
			switch {
			case e.Type()&fs.ModeSymlink != 0:
				if envName(name) && regularFile(path) {
					files = append(files, path)
				}
			case e.IsDir():
				switch {
				case slices.Contains(envWalkSkip, name):
				case d.depth == maxDepth:
					complete = false
				default:
					queue = append(queue, dir{path, d.depth + 1})
				}
			case e.Type().IsRegular() && envName(name):
				files = append(files, path)
			}
		}
	}
	return files, complete
}

func envName(name string) bool {
	return name == ".env" || strings.HasPrefix(name, ".env.")
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
