package settings

import (
	"runtime/debug"
	"testing"
)

// a build from a checkout says it is a development build and names its commit; a released one shows its version
func TestAboutVersionReadsTheBuild(t *testing.T) {
	checkout := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "86c4e8018aa1bb2cc3dd"}, {Key: "vcs.time", Value: "2026-12-06T03:00:00Z"}, {Key: "vcs.modified", Value: "true"},
	}}
	if version, detail := versionOf(checkout); version != "Development build" || detail != "commit 86c4e8018aa1+ · 2026-12-06T03:00:00Z" {
		t.Fatalf("checkout build = %q, %q", version, detail)
	}
	released := &debug.BuildInfo{Main: debug.Module{Version: "v2.0.1"}}
	if version, detail := versionOf(released); version != "Version v2.0.1" || detail != "" {
		t.Fatalf("released build = %q, %q", version, detail)
	}
}
