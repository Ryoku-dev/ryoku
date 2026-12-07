package installerplan

import (
	"reflect"
	"strings"
	"testing"
)

func TestRyoniIsAFirstLoginChoiceOnEveryEdition(t *testing.T) {
	for _, edition := range []string{"arch", "cachyos", "void", "fedora"} {
		p := ResolveSource(edition)
		if edition == "void" || edition == "fedora" {
			var err error
			if p, err = ResolveEdition(editionTable(t, edition)); err != nil {
				t.Fatal(err)
			}
		}
		item, ok := p.Component("ryoni")
		if !ok || !item.Available || item.Locked {
			t.Fatalf("%s: ryoni must be an available, unlocked choice: %+v", edition, item)
		}
		c := item.Component
		if c.Delivery != DeliveryFirstLogin || c.DefaultOn || c.NeedsNetwork || len(c.Packages) > 0 || len(c.DesktopIDs) > 0 || c.Group != "ryoku-apps" {
			t.Fatalf("%s: ryoni row = %+v", edition, c)
		}
		selected := p.DefaultComponents()
		if got := p.SelectedFirstLogin(selected); len(got) != 0 {
			t.Fatalf("%s: first-login choices on by default: %v", edition, got)
		}
		selected["ryoni"] = true
		if got := p.SelectedFirstLogin(selected); !reflect.DeepEqual(got, []string{"ryoni"}) {
			t.Fatalf("%s: first-login choices = %v, want [ryoni]", edition, got)
		}
		for _, id := range p.SelectedDownloads(selected) {
			if id == "ryoni" {
				t.Fatalf("%s: ryoni was offered as a download", edition)
			}
		}
	}
	if got := FirstLoginMarker("ryoni"); got != "ryoku/first-login/ryoni" {
		t.Fatalf("marker = %q", got)
	}
}

func TestFirstLoginRowsMustShipWithTheDesktop(t *testing.T) {
	header := "id\tlabel\tgroup\tgroup_label\tpackages\tdesktop_ids\tdefault\tstep\tneeds_network\teditions\tlock_editions\tlock_reason\tdetail\tdelivery\n"
	for name, test := range map[string]struct{ row, want string }{
		"packages": {"x\tX\tg\tG\tpkg\t-\toff\tapps\tfalse\t*\t-\t-\t-\tfirst-login", "packages or desktop ids"},
		"desktop":  {"x\tX\tg\tG\t-\tx.desktop\toff\tapps\tfalse\t*\t-\t-\t-\tfirst-login", "packages or desktop ids"},
		"default":  {"x\tX\tg\tG\t-\t-\ton\tapps\tfalse\t*\t-\t-\t-\tfirst-login", "defaults on"},
		"network":  {"x\tX\tg\tG\t-\t-\toff\tapps\ttrue\t*\t-\t-\t-\tfirst-login", "needs the network"},
	} {
		_, err := parseComponents([]byte(header + test.row + "\n"))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: err = %v, want %q", name, err, test.want)
		}
	}
	if _, err := parseComponents([]byte(header + "x\tX\tg\tG\t-\t-\toff\tapps\tfalse\t*\t-\t-\t-\tfirst-login\n")); err != nil {
		t.Fatalf("valid first-login row rejected: %v", err)
	}
}
