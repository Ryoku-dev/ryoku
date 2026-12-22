package main

import (
	"reflect"
	"testing"
)

func TestStyleOwnersMatchLoginsWithoutCase(t *testing.T) {
	for _, login := range []string{"neur0map", "Neur0map", "NEUR0MAP"} {
		if !styleOwnedBy("stand", login) || !reflect.DeepEqual(stylesOwnedBy(login), []string{"stand"}) {
			t.Fatal(login, "does not own the Stand style")
		}
	}
	for _, c := range [][2]string{{"stand", "friend"}, {"stand", "neur0map2"}, {"stand", ""}, {"gold", "neur0map"}, {"", "neur0map"}} {
		if styleOwnedBy(c[0], c[1]) {
			t.Fatal(c, "owns the style")
		}
	}
	if got := stylesOwnedBy("friend"); got == nil || len(got) != 0 {
		t.Fatal("a login without a style owns", got)
	}
}

// Badge status lists only the styles the badge's login owns.
func TestBadgeStatusOffersOnlyOwnedStyles(t *testing.T) {
	owner, _, _ := badgeTestKeys(t)
	setCardMachine(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	seed, _ := badgeDeviceSeed()
	for login, want := range map[string][]string{"kakyoin": {}, "Neur0map": {"stand"}} {
		if e := badgeActivate(badgeTestCode(t, 1, 2, owner, seed, login)); e != nil {
			t.Fatal(e)
		}
		if status, e := badgeStatus(false); e != nil || !reflect.DeepEqual(status.Styles, want) {
			t.Fatal("badge status offered the wrong styles for", login, status.Styles, e)
		}
	}
}
