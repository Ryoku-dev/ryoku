package doctor

import (
	"slices"
	"testing"
)

func TestMismarkedParts(t *testing.T) {
	info := `Name            : hyprland
Required By     : ryoku-desktop-hyprland

Name            : ryoku-cursors
Required By     : ryoku-desktop

Name            : ryoku-desktop-niri
Required By     : ryoku-desktop

Name            : ryoku-dictation
Required By     : ryoku-dictation-vulkan

Name            : ryotunes
Required By     : None
`
	ryoku := "ryoku-cursors\nryoku-desktop-niri\nryoku-dictation\nryotunes\n"
	if got := mismarkedParts(info, ryoku); !slices.Equal(got, []string{"ryoku-cursors"}) {
		t.Fatalf("got %v, want only ryoku-cursors", got)
	}
}
