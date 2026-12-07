package helper

import (
	"encoding/json"
	"slices"
	"time"

	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/wire"
)

// stale is how long the page may go unread before it reads again: the
// browsers connect and the programs come and go outside Oni without a word.
const stale = 5 * time.Second

// data is what the page last read of Oni Helper.
type data struct {
	status   wire.HelperStatus
	settings wire.HelperSettings
	actions  []wire.HelperAction
	excerpts []wire.HelperExcerpt
	voices   wire.HelperVoicesResult
	// names are the Gate's names for the model ids the settings hold.
	names map[string]string

	haveStatus, haveSettings, haveExcerpts bool
	haveActions, haveVoices                bool

	read    time.Time
	link    uint64
	reading int
	// failure is why the last read could not be made, in words.
	failure string
}

// loaded is true once what the page needs to draw its first lines was read.
func (d *data) loaded() bool { return d.haveStatus && d.haveSettings }

// on says Oni Helper is switched on, by the settings or the status, whichever
// was read last.
func (d *data) on() bool { return d.settings.On }

// reload reads everything the page shows again.
func (p *Page) reload(env *pages.Env) {
	d := &p.d
	d.read, d.link = env.Now(), env.Snap.Link
	store := env.Conn
	d.reading++
	conn.Call(store, wire.OpSettingsGet, wire.Empty{}, func(r wire.SettingsGetResult, err error) {
		d.reading--
		if err != nil {
			d.failure = sentence(err)
			return
		}
		d.settings, d.haveSettings, d.failure = r.Helper, true, ""
		p.nameModels(store)
	})
	d.reading++
	conn.Call(store, wire.OpHelperStatus, wire.Empty{}, func(r wire.HelperStatus, err error) {
		d.reading--
		if err != nil {
			d.failure = sentence(err)
			return
		}
		d.status, d.haveStatus = r, true
		if !r.On {
			// what the helper's own ops answer is refused while it is off
			d.actions, d.haveActions, d.voices, d.haveVoices = nil, false, wire.HelperVoicesResult{}, false
			return
		}
		p.readActions(store)
		p.readVoices(store)
	})
	d.reading++
	conn.Call(store, wire.OpHelperExcerpts, wire.Empty{}, func(r wire.HelperExcerptsResult, err error) {
		d.reading--
		if err != nil {
			return
		}
		d.excerpts, d.haveExcerpts = r.Excerpts, true
	})
}

func (p *Page) readActions(store *conn.Store) {
	conn.Call(store, wire.OpHelperActions, wire.Empty{}, func(r wire.HelperActionsResult, err error) {
		if err == nil {
			p.d.actions, p.d.haveActions = r.Actions, true
		}
	})
}

func (p *Page) readVoices(store *conn.Store) {
	conn.Call(store, wire.OpHelperVoices, wire.Empty{}, func(r wire.HelperVoicesResult, err error) {
		if err == nil {
			p.d.voices, p.d.haveVoices = r, true
		}
	})
}

// nameModels reads the Gate's names for the models the helper is set to.
func (p *Page) nameModels(store *conn.Store) {
	var ids []string
	for _, id := range []string{p.d.settings.ModelQuick, p.d.settings.ModelAsk} {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		p.d.names = nil
		return
	}
	conn.Call(store, wire.OpGateModels, wire.GateModelsArgs{IDs: ids}, func(r wire.GateModelsResult, err error) {
		if err != nil {
			return
		}
		names := map[string]string{}
		for _, m := range r.Models {
			names[m.ID] = m.Name
		}
		p.d.names = names
	})
}

// modelName is how the page says a Gate model id: its name when the Gate
// lists it, the id itself when it does not, "Auto" for none.
func (d *data) modelName(id string) string {
	if id == "" {
		return autoWord()
	}
	if name := d.names[id]; name != "" {
		return name
	}
	return id
}

// patch changes one setting and reads the page again once the daemon took it.
func (p *Page) patch(env *pages.Env, key string, value any) {
	env.Conn.SettingsPatch(key, value, func(err error) {
		if err != nil {
			p.d.failure = sentence(err)
		}
		p.reload(env)
	})
}

// follow starts the live view of the helper's topics, again when the link
// to the daemon is a new one.
func (p *Page) follow(env *pages.Env) {
	if p.stop != nil && p.followed == env.Snap.Link {
		return
	}
	p.unfollow()
	p.followed = env.Snap.Link
	p.stop = env.Conn.Follow([]string{wire.TopicHelperStatus, wire.TopicHelperSpeak}, func(topic string, raw []byte) {
		switch topic {
		case wire.TopicHelperStatus:
			var status wire.HelperStatus
			if json.Unmarshal(raw, &status) == nil {
				p.d.status, p.d.haveStatus = status, true
				// a change of state asks the rest to be read again at the next frame
				p.d.read = time.Time{}
			}
		case wire.TopicHelperSpeak:
			var event wire.HelperSpeakEvent
			if json.Unmarshal(raw, &event) == nil {
				p.speech.event(event)
			}
		}
	})
}

func (p *Page) unfollow() {
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
}
