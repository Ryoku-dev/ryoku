package helper

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

// field is a text field that writes its setting when Return is pressed or
// the field is left, and follows the setting while it is not being typed in.
type field struct {
	kit.TextField
	wasFocus bool
	synced   string
	started  bool
}

// sync keeps the text in step with value and reports a text the person
// committed.
func (f *field) sync(gtx layout.Context, value string) (string, bool) {
	focused := gtx.Focused(&f.Editor)
	if !focused && !f.wasFocus && (f.synced != value || !f.started) {
		f.SetText(value)
		f.synced, f.started = value, true
	}
	committed := submitted(gtx, &f.Editor) || f.wasFocus && !focused
	f.wasFocus = focused
	if committed {
		text := strings.TrimSpace(f.Text())
		if text != f.synced {
			f.synced = text
			return text, true
		}
	}
	return "", false
}

// cloud is one cloud engine's settings and the state of its key.
type cloud struct {
	key, url, model, voices field
	store, bind             widgets.Opener
	unlock                  kit.Plaque
	fail                    string
}

const (
	elevenKeyName = "ELEVENLABS_API_KEY"
	openaiKeyName = "OPENAI_TTS_API_KEY"
)

// cloudOf is an engine's settings as read.
func (p *Page) cloudOf(engine string) wire.HelperTTSCloud {
	if engine == wire.HelperEngineElevenLabs {
		return p.d.settings.TTS.ElevenLabs
	}
	return p.d.settings.TTS.OpenAI
}

// keyName is the Kura item an engine's key is kept in: the one the settings
// name, or the one Oni would create.
func (p *Page) keyName(engine string) string {
	if name := p.cloudOf(engine).Key; name != "" {
		return name
	}
	if engine == wire.HelperEngineElevenLabs {
		return elevenKeyName
	}
	return openaiKeyName
}

// address is where an engine's requests go.
func (p *Page) address(engine string) string {
	if u := p.cloudOf(engine).URL; u != "" {
		return u
	}
	if engine == wire.HelperEngineElevenLabs {
		return wire.HelperElevenLabsURL
	}
	return wire.HelperOpenAIURL
}

// binding is what lets Oni send an engine's key to its host: the host and
// how the key goes onto a request there. It asks first, as the Gate's does.
func (p *Page) binding(engine string) wire.Binding {
	b := wire.Binding{Kind: "host", Host: hostOf(p.address(engine)), Mode: wire.ModeAsk, Methods: []string{}, Attach: wire.Attach{Type: "bearer"}}
	if engine == wire.HelperEngineElevenLabs {
		b.Attach = wire.Attach{Type: "header", Name: "xi-api-key"}
	}
	if strings.HasPrefix(p.address(engine), "http://") {
		b.AllowHTTP = true
		b.AllowPrivate = true
	}
	return b
}

func keyState(state string) (string, palette.Tone) {
	switch state {
	case "stored":
		return i18n.T("Stored and bound"), palette.Alive
	case "locked":
		return i18n.T("Kura is locked"), palette.Attention
	case "missing":
		return i18n.T("Not in Kura"), palette.Attention
	case "unbound":
		return i18n.T("Not bound to the host"), palette.Attention
	}
	return i18n.T("No key named"), palette.Idle
}

func (p *Page) layoutCloud(env *pages.Env, c *cloud, engine string) layout.Widget {
	th := env.Th
	elevenlabs := engine == wire.HelperEngineElevenLabs
	return func(gtx layout.Context) layout.Dimensions {
		cur := p.cloudOf(engine)
		state := p.d.voices.OpenAIKey
		patchKey, patchURL, patchModel := wire.SettingHelperTTSOpenAIKey, wire.SettingHelperTTSOpenAIURL, wire.SettingHelperTTSOpenAIModel
		if elevenlabs {
			state = p.d.voices.ElevenLabsKey
			patchKey, patchURL, patchModel = wire.SettingHelperTTSElevenLabsKey, wire.SettingHelperTTSElevenLabsURL, wire.SettingHelperTTSElevenLabsModel
		}
		if text, ok := c.key.sync(gtx, cur.Key); ok {
			p.patch(env, patchKey, text)
		}
		if text, ok := c.url.sync(gtx, cur.URL); ok {
			p.patch(env, patchURL, text)
		}
		if text, ok := c.model.sync(gtx, cur.Model); ok {
			p.patch(env, patchModel, text)
		}
		if !elevenlabs {
			if text, ok := c.voices.sync(gtx, strings.Join(cur.Voices, ", ")); ok {
				var names []string
				for _, name := range strings.Split(text, ",") {
					if name = strings.TrimSpace(name); name != "" && !slices.Contains(names, name) {
						names = append(names, name)
					}
				}
				if names == nil {
					names = []string{}
				}
				p.patch(env, wire.SettingHelperTTSOpenAIVoices, names)
			}
		}
		binding := p.binding(engine)
		if c.store.Clicked(gtx) {
			p.speech.key.open(gtx, engine, false, c.store.Anchor())
		}
		if c.bind.Clicked(gtx) {
			p.speech.key.open(gtx, engine, true, c.bind.Anchor())
		}
		if c.unlock.Clicked(gtx) {
			env.Conn.KuraUnlockPrompt(func(err error) {
				if err != nil {
					c.fail = sentence(err)
				}
			})
		}

		word, tone := keyState(state)
		c.key.Label, c.key.Mono, c.key.Placeholder = i18n.T("Kura item that holds the key"), true, p.keyName(engine)
		c.key.Help = i18n.T("The key itself stays in Kura. Oni sends it only to the host below, and never shows it again.")
		c.url.Label, c.url.Mono, c.url.Placeholder = i18n.T("Server address"), true, p.address(engine)
		c.model.Label, c.model.Mono, c.model.Placeholder = i18n.T("Speech model"), true, wire.HelperElevenLabsModel
		if !elevenlabs {
			c.model.Placeholder = wire.HelperOpenAIModel
			c.voices.Label, c.voices.Placeholder = i18n.T("Voice names the server takes"), "alloy, nova"
			c.voices.Help = i18n.T("Separated by commas. Empty uses OpenAI's own voices.")
		}
		c.store.Kind, c.store.Icon, c.store.Label = kit.PlaqueLine, look.Icon.Key, i18n.T("Store key")
		c.bind.Kind, c.bind.Label = kit.PlaqueGold, i18n.Tf("Let Oni use it at %s", binding.Host)
		c.unlock.Kind, c.unlock.Label = kit.PlaqueGold, i18n.T("Unlock Kura")

		name := i18n.T("ElevenLabs")
		if !elevenlabs {
			name = i18n.T("An OpenAI-compatible server")
		}
		fields := []layout.Widget{
			beside(th.Sp.S3,
				func(gtx layout.Context) layout.Dimensions {
					return widgets.Chip{Text: word, Tone: tone}.Layout(gtx, th)
				},
				line(th, mono(th, 12), th.R.Fg2, binding.Host),
			),
			gap(th.Sp.S3),
		}
		if !elevenlabs {
			fields = append(fields,
				func(gtx layout.Context) layout.Dimensions { return c.url.Layout(gtx, th) }, gap(th.Sp.S3))
		}
		fields = append(fields,
			func(gtx layout.Context) layout.Dimensions { return c.key.Layout(gtx, th) }, gap(th.Sp.S3))
		if !elevenlabs {
			fields = append(fields,
				func(gtx layout.Context) layout.Dimensions { return c.voices.Layout(gtx, th) }, gap(th.Sp.S3))
		}
		fields = append(fields,
			func(gtx layout.Context) layout.Dimensions { return c.model.Layout(gtx, th) }, gap(th.Sp.S3),
			beside(th.Sp.S2,
				func(gtx layout.Context) layout.Dimensions { return c.store.Layout(gtx, th) },
				func(gtx layout.Context) layout.Dimensions {
					if state != "unbound" {
						return layout.Dimensions{}
					}
					return c.bind.Layout(gtx, th)
				},
				func(gtx layout.Context) layout.Dimensions {
					if state != "locked" {
						return layout.Dimensions{}
					}
					return c.unlock.Layout(gtx, th)
				},
			),
			fault(th, c.fail),
		)
		return column(gtx,
			gap(th.Sp.S3),
			line(th, th.T.Row, th.R.Fg, name),
			gap(th.Sp.S3),
			func(gtx layout.Context) layout.Dimensions { return column(gtx, fields...) },
		)
	}
}
