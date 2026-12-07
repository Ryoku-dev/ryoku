package browser

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// TestMain also lets the test binary stand in for onid's bridge role and
// for a browser that speaks the DevTools protocol on its pipe.
func TestMain(m *testing.M) {
	switch {
	case os.Getenv("ONID_ROLE") == BridgeRole:
		os.Exit(BridgeMain(os.Args[1:]))
	case os.Getenv("ONI_TEST_ROLE") == "fake-browser":
		os.Exit(fakeBrowser())
	case os.Getenv("ONI_TEST_ROLE") == "fake-obscura":
		os.Exit(fakeObscura())
	}
	os.Exit(m.Run())
}

// fakeBrowser answers every command on fd 3 with a result on fd 4 and logs
// its arguments next to its profile, until the pipe closes.
func fakeBrowser() int {
	for _, a := range os.Args[1:] {
		if dir, ok := strings.CutPrefix(a, "--user-data-dir="); ok {
			os.WriteFile(dir+"/../chrome-argv.log", []byte(strings.Join(os.Args[1:], "\x00")), 0o600)
		}
	}
	in := bufio.NewReader(os.NewFile(3, "in"))
	out := os.NewFile(4, "out")
	for {
		msg, err := in.ReadBytes(0)
		if err != nil {
			// the pipe closed: stay up the way a browser does until killed
			time.Sleep(time.Hour)
			return 0
		}
		var cmd struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		json.Unmarshal(msg[:len(msg)-1], &cmd)
		reply, _ := json.Marshal(map[string]any{"id": cmd.ID, "result": map[string]string{"product": "Fake/1.0", "echo": cmd.Method}})
		out.Write(append(reply, 0))
	}
}
