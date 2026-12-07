package shell

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/anim"

	onidemo "ryoku/oni/app/internal/oni/demo"
)

// newLiveChatsStage is the app with its motion on and the Chat place on
// Oni's demo chats, the family of threads included.
func newLiveChatsStage(t *testing.T, size image.Point) *stage {
	t.Helper()
	anim.SetReduce(false)
	s := openStage(t, size, true, Options{liveChats: true})
	s.awaitOni("Oni's chats are read", func() bool { return s.runtime.store.ChatsLive() })
	// Oni's demo stamps its chats with the time it runs at, not the preview's epoch
	s.now = time.Now()
	return s
}

// A chat at rest asks for no frames: the list, the header, the stream and the
// composer settle once the work in them is done, a chat that waits on a
// question included.
func TestTheChatPlaceRequestsNoFramesAtRest(t *testing.T) {
	for route, title := range map[string]string{
		"chat":                         "",
		"chat/" + onidemo.ThreadParent: "Set up the pnpm workspace, rename",
		"chat/" + onidemo.ThreadFooter: "Fix the footer links, rename",
		"chat/" + onidemo.ThreadFork:   "Build the commit graph, rename",
		"chat/" + onidemo.ThreadUpdate: "Why did the last update fail?, rename",
	} {
		t.Run(route, func(t *testing.T) {
			s := newLiveChatsStage(t, image.Pt(1440, 900))
			s.open(route)
			if title != "" && !s.shows(title) {
				t.Fatalf("%s opened no chat; on screen: %v", route, s.names())
			}
			s.finishDemoWork(onidemo.ThreadParent)
			// Gio's focused caret stops blinking after ten seconds; this
			// interval starts after that finite animation has settled.
			if frames := s.idleFrames(11*time.Second, 10*time.Second); frames != 0 {
				t.Errorf("%s requested %d frames over ten idle seconds", route, frames)
			}
		})
	}
}

// the pointer over the list and the stream is no reason to keep drawing
func TestTheChatPlaceRequestsNoFramesUnderAStillPointer(t *testing.T) {
	s := newLiveChatsStage(t, image.Pt(1440, 900))
	s.open("chat/" + onidemo.ThreadFooter)
	s.finishDemoWork("")
	s.queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(float32(s.size.X)/2, float32(s.size.Y)/2)})
	if frames := s.idleFrames(11*time.Second, 10*time.Second); frames != 0 {
		t.Errorf("a still pointer over the chat requested %d frames over ten idle seconds", frames)
	}
}

// the control for the two above: a chat that works does ask for frames, so a
// count of none means the stage saw the page and not that it saw nothing
func TestAWorkingChatAsksForFramesAndStopsWithItsWork(t *testing.T) {
	s := newLiveChatsStage(t, image.Pt(1440, 900))
	s.open("chat/" + onidemo.ThreadAudit)
	frames := s.idleFrames(2*time.Second, 10*time.Second)
	t.Logf("active work: %d frames over ten seconds", frames)
	// the marks share one low-rate clock; a frame per display refresh would be several times this
	if frames < 100 || frames > 160 {
		t.Fatalf("a working chat requested %d frames in ten seconds, want a shared low-rate mark", frames)
	}
	s.finishDemoWork("")
	if frames := s.idleFrames(0, time.Second); frames != 0 {
		t.Errorf("a finished chat requested %d further frames in one second", frames)
	}
}
