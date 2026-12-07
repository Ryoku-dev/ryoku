package shell

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"ryoku/oni/app/internal/protocol"
)

func (s *stage) startedOn(model string) (protocol.SessionInfo, bool) {
	for _, info := range s.runtime.store.Snapshot().Sessions {
		if strings.HasPrefix(info.ID, "agent-demo-") && info.Model == model {
			return info, true
		}
	}
	return protocol.SessionInfo{}, false
}

// the model picked on the new chat is the one its session starts on, and the chat then shows it
func TestTheBoardPicksTheModelASessionStartsOn(t *testing.T) {
	stage := newStage(t, image.Pt(1440, 900))
	stage.open("chat")
	stage.await("the native model list loads", func() bool {
		_, shown := stage.named("Model: Auto")
		return shown
	})
	stage.click("Model: Auto")
	stage.click("Smart")
	if _, shown := stage.named("Model: Smart"); !shown {
		t.Fatalf("the pick did not reach the composer's model control; on screen: %v", stage.names())
	}
	stage.typeText("fix the build")
	stage.press(key.NameReturn, 0)
	var info protocol.SessionInfo
	stage.await("session.new carries the model", func() bool {
		var ok bool
		info, ok = stage.startedOn(protocol.RouteSmart)
		return ok
	})
	stage.await("the session opens on that model", func() bool {
		_, shown := stage.named("Model: Smart")
		return shown && stage.shell.router.Current().Session == info.ID
	})
}
