package models

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"ryoku/oni/wire"
)

func (s *stage) models(args wire.GateModelsArgs) wire.GateModelsResult {
	s.t.Helper()
	var got wire.GateModelsResult
	done := false
	if args.Abilities == nil {
		args.Abilities = []string{}
	}
	s.store.GateModels(args, func(result wire.GateModelsResult, err error) {
		if err != nil {
			s.t.Errorf("read the models: %v", err)
		}
		got, done = result, true
	})
	s.await("the models are read", func() bool { return done })
	return got
}

func (s *stage) route(id string) wire.Route {
	s.t.Helper()
	var got wire.GateRoutesResult
	done := false
	s.store.GateRoutes(func(result wire.GateRoutesResult, err error) {
		if err != nil {
			s.t.Errorf("read the routes: %v", err)
		}
		got, done = result, true
	})
	s.await("the routes are read", func() bool { return done })
	for _, r := range got.Routes {
		if r.ID == id {
			return r
		}
	}
	return wire.Route{}
}

func (s *stage) client(name string) wire.Client {
	s.t.Helper()
	var got wire.GateClientsResult
	done := false
	s.store.GateClients(func(result wire.GateClientsResult, err error) {
		if err != nil {
			s.t.Errorf("read the clients: %v", err)
		}
		got, done = result, true
	})
	s.await("the clients are read", func() bool { return done })
	for _, c := range got.Clients {
		if c.Name == name {
			return c
		}
	}
	return wire.Client{}
}

// shownModels is the count the Models tab says it shows.
func (s *stage) shownModels() int {
	s.t.Helper()
	n, err := strconv.Atoi(strings.ReplaceAll(s.description("Models shown"), ",", ""))
	if err != nil {
		s.t.Fatalf("the model count reads %q", s.description("Models shown"))
	}
	return n
}

func TestModelsAreSearchedAsTypedAndNarrowedByChips(t *testing.T) {
	s := newStage(t, stageOptions{route: "models"})
	all := s.models(wire.GateModelsArgs{Limit: 1}).Total
	if got := s.shownModels(); got != all || got < 2000 {
		t.Fatalf("the tab shows %d models, the Gate knows %d", got, all)
	}
	s.press("F", key.ModShortcut)
	if !s.holds(&s.page.catalogue.search.Editor) {
		t.Fatal("Ctrl F did not reach the model search")
	}
	s.write("coder")
	want := s.models(wire.GateModelsArgs{Query: "coder", Limit: 1}).Total
	s.await("the search narrows the list", func() bool { return s.shownModels() == want })
	if want == 0 || want >= all {
		t.Fatalf("searching for coder matches %d of %d", want, all)
	}
	s.click("Tools", semantic.Button)
	s.click("Local", semantic.Button)
	both := s.models(wire.GateModelsArgs{Query: "coder", Abilities: []string{"tools", "local"}, Limit: 1}).Total
	s.await("the chips narrow the list", func() bool { return s.shownModels() == both })
	if !s.must("Tools", semantic.Button).Desc.Selected || !s.must("Local", semantic.Button).Desc.Selected {
		t.Error("two chips cannot be on together")
	}
	s.click("Tools", semantic.Button)
	local := s.models(wire.GateModelsArgs{Query: "coder", Abilities: []string{"local"}, Limit: 1}).Total
	s.await("a chip turned off widens the list", func() bool { return s.shownModels() == local })
}

func TestTheModelListReadsFurtherPagesAsItIsScrolled(t *testing.T) {
	s := newStage(t, stageOptions{route: "models"})
	if len(s.page.catalogue.pages) != 1 {
		t.Fatalf("%d pages were read before any scrolling", len(s.page.catalogue.pages))
	}
	over := image.Pt(s.size.X/2, s.size.Y*3/4)
	for range 60 {
		s.wheel(over, 400)
	}
	s.await("a second page is read", func() bool { return len(s.page.catalogue.pages[1]) > 0 })
	if got := len(s.page.catalogue.visible); got == 0 || got > 40 {
		t.Errorf("%d rows are laid out of %d", got, s.page.catalogue.total)
	}
}

func TestAModelIsMadeAFavouriteByPointerAndByKeyboard(t *testing.T) {
	s := newStage(t, stageOptions{route: "models"})
	favourites := func() int { return s.models(wire.GateModelsArgs{Abilities: []string{"favourite"}, Limit: 1}).Total }
	before := favourites()
	s.click("Make Gemma 3 a favourite", semantic.Button)
	s.await("Gemma 3 is a favourite", func() bool { return favourites() == before+1 })
	if _, ok := s.control("Take Gemma 3 off the favourites", semantic.Button); !ok {
		t.Fatal("the star does not show the model is a favourite")
	}
	// by keyboard: the star holds the focus, Return flips it, Down goes to the next model's star
	first, _ := s.page.catalogue.model(1)
	s.tabTo("Gemma 3's star", &s.page.catalogue.star(first.ID).plaque.Clickable)
	s.press(key.NameReturn, 0)
	s.await("Gemma 3 is no favourite", func() bool { return favourites() == before })
	s.press(key.NameDownArrow, 0)
	next, _ := s.page.catalogue.model(2)
	if !s.holds(&s.page.catalogue.star(next.ID).plaque.Clickable) {
		t.Error("Down did not move to the next model's star")
	}
	// the Favourites chip shows only them
	s.click("Favourites", semantic.Button)
	s.await("only favourites are listed", func() bool { return s.shownModels() == before })
}

func TestARefusedFavouriteIsTakenBackAndSaysWhy(t *testing.T) {
	s := newStage(t, stageOptions{route: "models"})
	s.daemon.FailGate(wire.OpGateModelFavourite, "Oni could not save the favourites.")
	s.click("Make Gemma 3 a favourite", semantic.Button)
	s.await("the refusal is said", func() bool { return s.shows("Oni could not save the favourites.") })
	if _, ok := s.control("Make Gemma 3 a favourite", semantic.Button); !ok {
		t.Error("the star stays filled after the daemon refused")
	}
}

func TestAModelThatCannotAnswerSaysWhyInOneSentence(t *testing.T) {
	s := newStage(t, stageOptions{route: "models"})
	unlock(t, s)
	s.press("F", key.ModShortcut)
	s.write("gpt-5-mini")
	s.await("the model is found", func() bool { return s.shows("openai/gpt-5-mini") })
	// OpenAI is off in the demo
	if !s.shows("Its provider is turned off.") {
		t.Fatalf("a model of a provider that is off does not say so; there is: %s", strings.Join(s.names(), " | "))
	}
}

func TestARouteIsReorderedByKeyboard(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes/smart"})
	before := s.route("smart").Targets
	handle := &s.page.routes.order.row(before[0]).handle.Clickable
	s.tabTo("the first model's handle", handle)
	s.press(key.NameDownArrow, key.ModAlt)
	want := []string{before[1], before[0], before[2], before[3]}
	s.await("the order is saved", func() bool { return slices.Equal(s.route("smart").Targets, want) })
	if !s.holds(handle) {
		t.Error("the keyboard did not stay on the row it moved")
	}
	s.press(key.NameUpArrow, key.ModAlt)
	s.await("the order is back", func() bool { return slices.Equal(s.route("smart").Targets, before) })
	// the top row has nowhere to go up to
	s.press(key.NameUpArrow, key.ModAlt)
	s.settle()
	if got := s.route("smart").Targets; !slices.Equal(got, before) {
		t.Errorf("moving the first row up changed the order to %v", got)
	}
}

func TestARouteIsReorderedByDragging(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes/smart"})
	before := s.route("smart").Targets
	from := centre(s.must("Move Claude Sonnet 4.5", semantic.Button))
	to := from.Add(image.Pt(0, 2*reorderRowHeight+6))
	s.hold(from, to)
	if index, dragging := s.page.routes.order.Dragging(); !dragging || index != 0 {
		t.Fatalf("the first row is not in hand: %d, %v", index, dragging)
	}
	if got := s.route("smart").Targets; !slices.Equal(got, before) {
		t.Fatal("the order was saved before the row was let go")
	}
	s.release(to)
	want := []string{before[1], before[2], before[0], before[3]}
	s.await("the order is saved", func() bool { return slices.Equal(s.route("smart").Targets, want) })
}

func TestAModelIsTakenOutOfARouteAndOneIsAddedFromTheSearch(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes/fast"})
	before := s.route("fast").Targets
	s.click("Take "+s.page.routes.known[before[0]].Name+" out of the route", semantic.Button)
	s.await("the model is out", func() bool { return len(s.route("fast").Targets) == len(before)-1 })

	s.press("F", key.ModShortcut)
	if !s.holds(&s.page.routes.finder.search.Editor) {
		t.Fatal("Ctrl F did not reach the route's model search")
	}
	s.write("gemma3")
	s.await("the search answers", func() bool { return len(s.page.routes.finder.results) > 0 })
	first := s.page.routes.finder.results[0]
	s.click("Add "+first.Name, semantic.Button)
	s.await("the model is in the route", func() bool { return slices.Contains(s.route("fast").Targets, first.ID) })
	if got := s.route("fast").Targets; got[len(got)-1] != first.ID {
		t.Errorf("the added model is not last: %v", got)
	}

	// by keyboard: type, Return takes the first match
	s.write("phi4")
	s.await("the search answers again", func() bool {
		return len(s.page.routes.finder.results) > 0 && strings.Contains(s.page.routes.finder.results[0].ID, "phi4")
	})
	second := s.page.routes.finder.results[0]
	s.press(key.NameReturn, 0)
	s.await("the second model is in the route", func() bool { return slices.Contains(s.route("fast").Targets, second.ID) })
}

func TestARouteOfOnesOwnIsMadeSetLocalOnlyAndRemoved(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes"})
	s.click("New route", semantic.Button)
	s.write("Night shift")
	if !s.shows("A harness will ask for it as oni/night-shift.") {
		t.Errorf("the dialog does not say how the route is asked for; there is: %s", strings.Join(s.names(), " | "))
	}
	s.press(key.NameReturn, 0)
	s.await("the route exists", func() bool { return s.route("night-shift").ID != "" })
	// an empty route is in automatic order, and says what that means
	if !s.shows("Automatic order") || !s.showsPart("so Oni chooses each time") {
		t.Fatalf("an empty route does not say it is in automatic order; there is: %s", strings.Join(s.names(), " | "))
	}
	s.click("Local only", semantic.Switch)
	s.await("the route is local only", func() bool { return s.route("night-shift").LocalOnly })

	// the same name again is refused before the daemon is asked
	s.click("New route", semantic.Button)
	s.write("Night shift")
	s.click("Make route", semantic.Button)
	if !s.shows("There is already a route that is asked for as oni/night-shift.") {
		t.Error("a second route with the same name is not refused")
	}
	s.click("Cancel", semantic.Button)

	s.click("Remove route", semantic.Button)
	s.accept("Remove route")
	s.await("the route is gone", func() bool { return s.route("night-shift").ID == "" })
}

func TestABuiltInRouteStaysAndARefusedChangeIsToldAndUndone(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes/local"})
	if _, ok := s.control("Remove route", semantic.Button); ok {
		t.Error("a built-in route offers to be removed")
	}
	if _, ok := s.control("Local only", semantic.Switch); ok {
		t.Error("a built-in route offers its local-only switch")
	}
	before := s.route("local").Targets
	s.daemon.FailGate(wire.OpGateRoutePut, "Oni could not save the route.")
	s.click("Take Gemma 3 out of the route", semantic.Button)
	s.await("the refusal is said", func() bool { return s.shows("Oni could not save the route.") })
	s.await("the model is back in the list", func() bool {
		_, ok := s.control("Take Gemma 3 out of the route", semantic.Button)
		return ok
	})
	if got := s.route("local").Targets; !slices.Equal(got, before) {
		t.Errorf("a refused change altered the route: %v", got)
	}
}

func TestAClientIsMadeAndItsTokenIsShownOnce(t *testing.T) {
	s := newStage(t, stageOptions{route: "clients"})
	s.click("New client", semantic.Button)
	s.click("Make client", semantic.Button)
	if !s.showsPart("Give the client a name") {
		t.Fatal("a client with no name is not refused")
	}
	s.write("Backup script")
	s.press(key.NameReturn, 0)
	s.await("the token is shown", func() bool { return s.shows("Copy token") })
	token := s.page.clients.form.token
	if !strings.HasPrefix(token, "oni-") || !s.shows(token) {
		t.Fatalf("the token %q is not on screen", token)
	}
	if !s.showsPart("This token is not shown again.") {
		t.Error("the dialog does not say the token is shown once")
	}
	s.click("Copy token", semantic.Button)
	if !s.shows("Copied") {
		t.Error("copying the token does not say so")
	}
	s.click("Done", semantic.Button)
	if s.shows(token) {
		t.Fatal("the token is still on screen after the dialog closed")
	}
	if s.page.clients.form.token != "" {
		t.Error("the page keeps the token after the dialog closed")
	}
	made := s.client("Backup script")
	if made.ID == "" {
		t.Fatal("the daemon has no such client")
	}
	if s.page.clients.selected != made.ID {
		t.Errorf("the new client is not the one open: %q", s.page.clients.selected)
	}
	// opening the dialog again starts clean
	s.click("New client", semantic.Button)
	if s.shows(token) || s.shows("Copy token") {
		t.Error("the dialog shows the old token when opened again")
	}
}

func TestAClientsMappingAndPassThroughAreChanged(t *testing.T) {
	s := newStage(t, stageOptions{route: "clients/claude"})
	if !s.showsPart("keeps using its own sign-in through the Gate while pass-through is on, and nothing of that sign-in is stored") {
		t.Fatal("the pass-through of a subscription harness is not explained")
	}
	// haiku goes to the fast route in the demo: send it to the client's own provider
	s.click("Route Fast", semantic.Button)
	s.click("Choose Its own provider", semantic.Button)
	s.await("haiku goes to its own provider", func() bool { return s.client("Claude Code").Mapping["haiku"] == mapNative })

	// by keyboard: open the same line, walk to a route, Return takes it
	s.tabTo("the haiku line", &s.page.clients.targets["haiku"].Clickable)
	s.press(key.NameReturn, 0)
	s.press(key.NameDownArrow, 0)
	if got := s.client("Claude Code").Mapping["haiku"]; got != mapNative {
		t.Fatalf("walking the choices changed the mapping to %q", got)
	}
	s.press(key.NameReturn, 0)
	s.await("haiku goes to a route", func() bool { return strings.HasPrefix(s.client("Claude Code").Mapping["haiku"], mapRoute) })

	s.click("Pass-through", semantic.Switch)
	s.await("pass-through is off", func() bool { return !s.client("Claude Code").Passthrough })
}

func TestAClientIsRevokedOnlyAfterTheQuestion(t *testing.T) {
	s := newStage(t, stageOptions{route: "clients"})
	s.click("Zed editor", semantic.Button)
	s.click("Revoke client", semantic.Button)
	if s.client("Zed editor").ID == "" {
		t.Fatal("the client was revoked before the question was answered")
	}
	s.accept("Revoke client")
	s.await("the client is gone", func() bool { return s.client("Zed editor").ID == "" })
	if _, ok := s.control("Zed editor", semantic.Button); ok {
		t.Error("the revoked client is still listed")
	}
}

func TestARefusedClientChangeIsToldAndUndone(t *testing.T) {
	s := newStage(t, stageOptions{route: "clients/claude"})
	s.daemon.FailGate(wire.OpGateClientPut, "Oni could not save the client.")
	s.click("Pass-through", semantic.Switch)
	s.await("the refusal is said", func() bool { return s.shows("Oni could not save the client.") })
	s.await("the switch is back on", func() bool { return s.must("Pass-through", semantic.Switch).Desc.Selected })
	if !s.client("Claude Code").Passthrough {
		t.Error("a refused change turned pass-through off")
	}
}

func TestTheSaversLevelIsSetAndARefusalIsTold(t *testing.T) {
	s := newStage(t, stageOptions{route: "savers"})
	if got := s.store.Snapshot().Gate.Savers; got != wire.SaversSafe {
		t.Fatalf("the demo starts at %q", got)
	}
	for _, level := range saverLevels {
		if !s.shows(saverWords(level)) {
			t.Errorf("the %s level has no sentence", level)
		}
	}
	s.click("Strong", semantic.Button)
	s.await("the level is strong", func() bool { return s.store.Snapshot().Gate.Savers == wire.SaversStrong })

	// by keyboard: the control is one stop, the arrows move the choice
	s.daemon.FailGate(wire.OpGateSet, "The Gate's settings could not be saved.")
	s.click("Off", semantic.Button)
	s.await("the refusal is said", func() bool { return s.shows("The Gate's settings could not be saved.") })
	if got := s.store.Snapshot().Gate.Savers; got != wire.SaversStrong {
		t.Errorf("a refused change set the level to %q", got)
	}
	s.await("the control shows the level that holds", func() bool { return s.must("Strong", semantic.Button).Desc.Selected })
}

func TestTheSavedTokensAreChartedAndCalledAnEstimate(t *testing.T) {
	s := newStage(t, stageOptions{route: "savers"})
	days := strings.Split(s.description("Estimated tokens saved each day"), ", ")
	if len(days) != 7 {
		t.Fatalf("the chart has %d days: %v", len(days), days)
	}
	if !strings.HasPrefix(days[6], "Wednesday 2 December") {
		t.Errorf("the last day is %q, want today", days[6])
	}
	if s.description("Estimated tokens saved in the last seven days") == "" || !s.showsPart("An estimate:") {
		t.Errorf("the figure is not called an estimate; there is: %s", strings.Join(s.names(), " | "))
	}
}

func TestAFormPressedBeforeItIsFilledSendsNothingAndAsksForTheField(t *testing.T) {
	s := newStage(t, stageOptions{route: "routes"})
	before := len(s.page.data.routes.items)
	s.click("New route", semantic.Button)
	s.click("Make route", semantic.Button)
	if !s.shows("Give the route a name with a letter or a digit in it.") {
		t.Errorf("an empty route form does not say what is missing; there is: %s", strings.Join(s.names(), " | "))
	}
	if !s.holds(&s.page.routes.form.name.Editor) {
		t.Error("the keyboard was not taken to the name")
	}
	if len(s.page.data.routes.items) != before || s.page.routes.form.busy {
		t.Error("a route was sent with no name")
	}
	s.write("Night shift")
	if s.shows("Give the route a name with a letter or a digit in it.") {
		t.Error("the line stays up once the name is typed")
	}
}
