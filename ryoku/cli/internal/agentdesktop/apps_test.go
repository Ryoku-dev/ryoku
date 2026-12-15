package agentdesktop

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The SSH list names servers for the agent; where they are and which key
// opens them stays on this machine.
func TestAppListsLeaveOutAddressesAndPaths(t *testing.T) {
	bin := t.TempDir()
	tools := map[string]string{
		"ryossh":   `[{"alias":"box","hostName":"192.168.1.9","user":"me","identityFile":"~/.ssh/id_rsa","group":"home","tags":["nas"],"pinned":true}]`,
		"ryoport":  `[{"name":"web","image":"nginx","state":"running","mounts":[{"source":"/home/me/site"}],"compose":{"workingDir":"/home/me"},"ports":[{"containerPort":80,"hostPort":8080,"protocol":"tcp","hostIp":"127.0.0.1"}]}]`,
		"ryostore": `{"categories":[{"id":"subshells","name":"Subshells","count":2,"installedCount":1,"description":"long"}],"items":[{"id":"oxta","name":"0xta","summary":"a bar","installed":true,"manifestSha256":"abc","art":"x.png"}]}`,
	}
	for name, out := range tools {
		script := "#!/bin/sh\nprintf '%s\\n' '" + out + "'\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	want := map[string][]string{
		"ssh.list":         {`"alias":"box"`, `"group":"home"`},
		"containers.list":  {`"name":"web"`, `"hostPort":8080`},
		"store.categories": {`"id":"subshells"`, `"installedCount":1`},
		"store.items":      {`"id":"oxta"`, `"installed":true`},
	}
	for id, parts := range want {
		op := catalog[slices.IndexFunc(catalog, func(op operation) bool { return op.ID == id })]
		out, err := op.execute(context.Background(), []string{"subshells"})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		for _, part := range parts {
			if !strings.Contains(out, part) {
				t.Errorf("%s lost %s: %s", id, part, out)
			}
		}
		for _, private := range []string{"192.168", "id_rsa", "/home/me", "hostIp", "manifestSha256", "description"} {
			if strings.Contains(out, private) {
				t.Errorf("%s kept %s: %s", id, private, out)
			}
		}
	}
}
