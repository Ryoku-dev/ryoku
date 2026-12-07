package prompt

import (
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

// socketPair is the channel the keeper really hands the window: a connected
// socket pair, with a buffer, unlike the pipe the stage tests use.
func socketPair(t *testing.T) (window, keeper net.Conn) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	ends := make([]net.Conn, 2)
	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), "socketpair")
		conn, err := net.FileConn(file)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		ends[i] = conn
		t.Cleanup(func() { conn.Close() })
	}
	return ends[0], ends[1]
}

// retryKeeper plays the keeper as the contract has it: the question goes out
// once, then it reads an answer and replies, until it accepts or runs out of
// tries. A second question on the channel would not decode as a verdict and
// would break the window, so sending one again is caught by the outcome.
type retryKeeper struct {
	heard chan Answer
	done  chan struct{}
}

func playKeeper(t *testing.T, keeper net.Conn, right string, tries int) *retryKeeper {
	t.Helper()
	k := &retryKeeper{heard: make(chan Answer, tries+1), done: make(chan struct{})}
	link := NewLink(keeper)
	if err := link.WriteRequest(approval); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(k.done)
		defer keeper.Close()
		for left := tries - 1; ; left-- {
			answer, err := link.ReadAnswer()
			if err != nil {
				return
			}
			k.heard <- answer
			if answer.Passphrase == right {
				_ = link.WriteVerdict(Verdict{OK: true})
				return
			}
			if link.WriteVerdict(Verdict{Message: "That passphrase is not right.", Left: left}) != nil || left <= 0 {
				return
			}
		}
	}()
	return k
}

func settled(t *testing.T, session *Session) State {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for session.State().Waiting {
		if time.Now().After(deadline) {
			t.Fatal("the keeper's verdict never reached the window")
		}
		time.Sleep(time.Millisecond)
	}
	return session.State()
}

func TestWrongWrongRightIsOneQuestionAndThreeAnswersOnOneChannel(t *testing.T) {
	windowEnd, keeperEnd := socketPair(t)
	keeper := playKeeper(t, keeperEnd, "right one", 3)
	session, err := Start(NewLink(windowEnd), nil)
	if err != nil {
		t.Fatal(err)
	}
	if session.Request().Title != approval.Title {
		t.Fatalf("the window took the question %q", session.Request().Title)
	}
	for attempt, left := range []int{2, 1} {
		session.Submit("wrong", ChoiceOnce)
		state := settled(t, session)
		if state.Outcome != Open || state.Left != left || state.Refusals != attempt+1 || state.Message != "That passphrase is not right." {
			t.Fatalf("after wrong try %d the window stands at %+v", attempt+1, state)
		}
	}
	session.Submit("right one", ChoiceOnce)
	if state := settled(t, session); state.Outcome != Accepted || state.Refusals != 2 {
		t.Fatalf("after the right passphrase the window stands at %+v", state)
	}
	<-keeper.done
	for i, want := range []string{"wrong", "wrong", "right one"} {
		if got := <-keeper.heard; got != (Answer{Passphrase: want, Choice: ChoiceOnce}) {
			t.Fatalf("the keeper heard %+v as answer %d", got, i+1)
		}
	}
}

func TestWrongWrongWrongEndsTheWindowAsRefusedNotAsLost(t *testing.T) {
	windowEnd, keeperEnd := socketPair(t)
	keeper := playKeeper(t, keeperEnd, "never typed", 3)
	session, err := Start(NewLink(windowEnd), nil)
	if err != nil {
		t.Fatal(err)
	}
	for attempt, left := range []int{2, 1, 0} {
		session.Submit("wrong", ChoiceOnce)
		state := settled(t, session)
		if state.Left != left || state.Refusals != attempt+1 {
			t.Fatalf("after wrong try %d the window stands at %+v", attempt+1, state)
		}
		want := Open
		if left == 0 {
			want = Refused
		}
		if state.Outcome != want {
			t.Fatalf("after wrong try %d the window ended as %d, want %d", attempt+1, state.Outcome, want)
		}
	}
	// the keeper closes its end after the last refusal; the window must not take that for a loss
	<-keeper.done
	time.Sleep(50 * time.Millisecond)
	if state := session.State(); state.Outcome != Refused || state.Message != "That passphrase is not right." {
		t.Fatalf("after the keeper hung up the window stands at %+v", state)
	}
	session.Submit("late", ChoiceOnce)
	if session.State().Waiting {
		t.Fatal("an answer was sent after the tries ran out")
	}
	if len(keeper.heard) != 3 {
		t.Fatalf("the keeper heard %d answers, want 3", len(keeper.heard))
	}
}
