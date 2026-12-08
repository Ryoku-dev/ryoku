package helper

import (
	"fmt"
	"image"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/layout"
	"ryoku-i18n"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/oni/conn"
	"ryoku/oni/app/internal/oni/pages"
	"ryoku/oni/app/internal/oni/widgets"
	"ryoku/oni/wire"
)

var (
	iconStop   = kit.Icon(symbols.Stop)
	iconPlay   = kit.Icon(symbols.PlayArrow)
	iconVolume = kit.Icon(symbols.VolumeUp)
)

// speech is the read-aloud setup.
type speech struct {
	engine kit.Segmented
	// engineSel is the engine the person turned to; empty follows the voice
	engineSel string

	voiceRow  kit.SettingRow
	voice     widgets.Opener
	voices    voiceChooser
	sample    kit.Plaque
	speedRow  kit.SettingRow
	speed     kit.Slider
	speedSent float64
	speedBusy bool

	fileRow  kit.SettingRow
	file     kit.TextField
	browse   kit.Plaque
	add      kit.Plaque
	fileFail string
	fileBusy bool
	removes  []kit.IconPlaque

	eleven, openai cloud
	key            keyDialog

	playing  bool
	run      string
	finished map[string]bool
	fail     string
	starting bool
}

// event follows a reading as the daemon reports it.
func (s *speech) event(e wire.HelperSpeakEvent) {
	switch e.Kind {
	case wire.HelperSpeakStart:
		if e.Run == s.run && !s.finished[e.Run] {
			s.playing = true
		}
	case wire.HelperSpeakDone, wire.HelperSpeakError:
		if s.finished == nil {
			s.finished = map[string]bool{}
		}
		s.finished[e.Run] = true
		if e.Run == s.run || s.run == "" {
			s.playing = false
			if e.Kind == wire.HelperSpeakError {
				s.fail = e.Error
			}
		}
	}
}

// the engines, in the order the control lists them
var engines = []string{wire.HelperEnginePiper, wire.HelperEngineElevenLabs, wire.HelperEngineOpenAI}

func engineWord(engine string) string {
	switch engine {
	case wire.HelperEngineElevenLabs:
		return "ElevenLabs"
	case wire.HelperEngineOpenAI:
		return i18n.T("OpenAI-compatible")
	}
	return "Piper"
}

// engineOf is the engine a voice id reads with.
func engineOf(id string) string {
	head, _, _ := strings.Cut(id, ":")
	switch head {
	case "elevenlabs":
		return wire.HelperEngineElevenLabs
	case "openai":
		return wire.HelperEngineOpenAI
	}
	return wire.HelperEnginePiper
}

// current is the voice the settings name, or the default one.
func (p *Page) currentVoice() (wire.HelperVoice, bool) {
	id := p.d.settings.TTS.Voice
	for _, v := range p.d.voices.Voices {
		if v.ID == id || id == "" && v.Default {
			return v, true
		}
	}
	return wire.HelperVoice{}, false
}

// engineNow is the engine the section shows.
func (p *Page) engineNow() string {
	if p.speech.engineSel != "" {
		return p.speech.engineSel
	}
	return engineOf(p.d.settings.TTS.Voice)
}

func voiceLabel(v wire.HelperVoice) string {
	if v.Language == "" {
		return v.Name
	}
	return v.Name + " · " + v.Language
}

func (p *Page) layoutRead(gtx layout.Context, env *pages.Env) layout.Dimensions {
	th, d, s := env.Th, &p.d, &p.speech
	if !d.haveVoices {
		return column(gtx, prose(th, th.T.Body, th.R.Fg2, i18n.T("Reading the voices.")))
	}
	tts := d.settings.TTS
	engine := p.engineNow()

	// the engine
	s.engine.Labels = make([]string, len(engines))
	for index, e := range engines {
		s.engine.Labels[index] = engineWord(e)
		if e == engine {
			s.engine.Selected = index
		}
	}
	if index, ok := s.engine.Changed(); ok {
		s.engineSel = engines[index]
		if engineOf(tts.Voice) != s.engineSel {
			for _, v := range d.voices.Voices {
				if v.Engine == s.engineSel || s.engineSel == wire.HelperEnginePiper && v.Engine == wire.HelperEnginePiper {
					if v.Installed {
						d.settings.TTS.Voice = v.ID
						p.patch(env, wire.SettingHelperTTSVoice, v.ID)
						break
					}
				}
			}
		}
		engine = s.engineSel
	}

	var parts []layout.Widget
	if !d.voices.Piper || !d.voices.Player {
		missing := i18n.T("Piper is not installed, so the built-in voices cannot read. It comes with Ryoku; updating Ryoku puts it back.")
		if d.voices.Piper && !d.voices.Player {
			missing = i18n.T("No sound player was found, so nothing can be played. Install pipewire or pulseaudio's player tools.")
		}
		parts = append(parts, callout(th, palette.Attention, missing), gap(th.Sp.S3))
	}
	parts = append(parts,
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
			return s.engine.Layout(gtx, th)
		},
		gap(th.Sp.S3),
		p.layoutVoice(env, engine),
		p.layoutSpeed(env),
	)
	switch engine {
	case wire.HelperEnginePiper:
		parts = append(parts, p.layoutLocal(env))
	case wire.HelperEngineElevenLabs:
		parts = append(parts, p.layoutCloud(env, &s.eleven, wire.HelperEngineElevenLabs))
	default:
		parts = append(parts, p.layoutCloud(env, &s.openai, wire.HelperEngineOpenAI))
	}
	_ = tts
	return column(gtx, parts...)
}

// voicesOf lists the voices of one engine; local files read with Piper.
func (p *Page) voicesOf(engine string) []wire.HelperVoice {
	var out []wire.HelperVoice
	for _, v := range p.d.voices.Voices {
		if v.Engine == engine {
			out = append(out, v)
		}
	}
	return out
}

func (p *Page) layoutVoice(env *pages.Env, engine string) layout.Widget {
	th, s := env.Th, &p.speech
	return func(gtx layout.Context) layout.Dimensions {
		list := p.voicesOf(engine)
		cur, ok := p.currentVoice()
		label := i18n.T("No voice")
		if ok && cur.Engine == engine {
			label = voiceLabel(cur)
		} else if len(list) > 0 {
			label = i18n.T("Choose a voice")
		}
		if s.voice.Clicked(gtx) && len(list) > 0 {
			s.voices.show(gtx, engine, s.voice.Anchor())
		}
		if s.sample.Clicked(gtx) {
			if s.playing {
				p.stopSample(env)
			} else if ok && cur.Engine == engine {
				p.playSample(env, cur)
			}
		}
		s.voiceRow.Title, s.voiceRow.First, s.voiceRow.NoReset = i18n.T("Voice"), true, true
		s.voiceRow.Detail = i18n.T("Press Sample to hear it.")
		if len(list) == 0 {
			s.voiceRow.Detail = noVoices(engine)
		}
		failure := s.fail
		if len(p.d.voices.Errors) > 0 && engine != wire.HelperEnginePiper {
			failure = strings.Join(p.d.voices.Errors, " ")
		}
		return column(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return s.voiceRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
					return beside(th.Sp.S2,
						func(gtx layout.Context) layout.Dimensions {
							s.voice.Kind, s.voice.Label = kit.PlaqueLine, label
							if len(list) == 0 {
								gtx = gtx.Disabled()
							}
							return s.voice.Layout(gtx, th)
						},
						func(gtx layout.Context) layout.Dimensions {
							s.sample.Small, s.sample.Kind = true, kit.PlaqueTonal
							s.sample.Icon, s.sample.Label = iconPlay, i18n.T("Sample")
							if s.playing {
								s.sample.Icon, s.sample.Label = iconStop, i18n.T("Stop")
							}
							s.sample.Busy = s.starting
							if !ok || cur.Engine != engine || !cur.Installed && !s.playing {
								gtx = gtx.Disabled()
							}
							return widgets.Action(gtx, th, &s.sample)
						},
					)(gtx)
				})
			},
			fault(th, failure),
			func(gtx layout.Context) layout.Dimensions {
				return s.voices.layout(gtx, env, p, list)
			},
		)
	}
}

func noVoices(engine string) string {
	switch engine {
	case wire.HelperEngineElevenLabs:
		return i18n.T("Store an ElevenLabs key below and its voices appear here.")
	case wire.HelperEngineOpenAI:
		return i18n.T("Name the server's voices below, or store its key, and they appear here.")
	}
	return i18n.T("No Piper voice was found. Add a voice file below.")
}

// playSample reads the voice's sample sentence aloud.
func (p *Page) playSample(env *pages.Env, v wire.HelperVoice) {
	s := &p.speech
	text := v.Sample
	if text == "" {
		text = i18n.T("The quick brown fox jumps over the lazy dog.")
	}
	s.starting, s.fail = true, ""
	conn.Call(env.Conn, wire.OpHelperSpeak, wire.HelperSpeakArgs{Text: text, Voice: v.ID, Speed: p.d.settings.TTS.Speed},
		func(r wire.HelperSpeakResult, err error) {
			s.starting = false
			if err != nil {
				s.fail = sentence(err)
				return
			}
			s.run = r.Run
			s.playing = !s.finished[r.Run]
		})
}

func (p *Page) stopSample(env *pages.Env) {
	s := &p.speech
	s.playing = false
	conn.Call(env.Conn, wire.OpHelperSpeakStop, wire.HelperSpeakStopArgs{}, func(wire.Empty, error) {})
}

// layoutSpeed is the reading speed, a slider with its value beside it.
func (p *Page) layoutSpeed(env *pages.Env) layout.Widget {
	th, s := env.Th, &p.speech
	return func(gtx layout.Context) layout.Dimensions {
		speed := p.d.settings.TTS.Speed
		if speed == 0 {
			speed = 1
		}
		s.speed.Min, s.speed.Max, s.speed.Step, s.speed.Label = wire.HelperSpeedMin, wire.HelperSpeedMax, .05, i18n.T("Reading speed")
		// what the slider says was moved is read before the settings put it back
		if s.speed.Changed() {
			speed = float64(int(float64(s.speed.Value)*20+.5)) / 20
			p.d.settings.TTS.Speed = speed
			p.sendSpeed(env, speed)
		}
		s.speed.Value = float32(speed)
		s.speedRow.Title, s.speedRow.NoReset = i18n.T("Speed"), true
		s.speedRow.Detail = i18n.T("1.0× is the voice's own pace.")
		return s.speedRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.speed.Layout(gtx, th) }),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(44)
					return line(th, mono(th, 12), th.R.Fg, fmt.Sprintf("%.2f×", speed))(gtx)
				}),
			)
		})
	}
}

// sendSpeed patches the speed once at a time, and again when the slider
// moved on while the first was on its way.
func (p *Page) sendSpeed(env *pages.Env, value float64) {
	s := &p.speech
	if s.speedBusy {
		s.speedSent = -1
		return
	}
	s.speedBusy, s.speedSent = true, value
	env.Conn.SettingsPatch(wire.SettingHelperTTSSpeed, value, func(err error) {
		s.speedBusy = false
		if err != nil {
			s.fail = sentence(err)
		}
		if s.speedSent < 0 {
			p.sendSpeed(env, p.d.settings.TTS.Speed)
			return
		}
		p.reload(env)
	})
}

// voiceChooser is the dialog that picks one voice of an engine.
type voiceChooser struct {
	dialog kit.Dialog
	engine string
	rows   []kit.Click
	cancel kit.Plaque
	list   widgets.List
	rail   kit.ScrollRail
}

func (c *voiceChooser) show(gtx layout.Context, engine string, from *widgets.Anchor) {
	c.engine = engine
	c.dialog.Open = true
	widgets.Grow(gtx, &c.dialog, from)
}

func (c *voiceChooser) layout(gtx layout.Context, env *pages.Env, p *Page, list []wire.HelperVoice) layout.Dimensions {
	th := env.Th
	env.Dialog(func(gtx layout.Context) layout.Dimensions {
		if len(c.rows) < len(list) {
			c.rows = append(c.rows, make([]kit.Click, len(list)-len(c.rows))...)
		}
		if c.cancel.Clicked(gtx) {
			c.dialog.Dismiss(gtx)
		}
		current := p.d.settings.TTS.Voice
		for index, v := range list {
			if c.rows[index].Clicked(gtx) && c.dialog.Open {
				if v.ID != current {
					p.d.settings.TTS.Voice = v.ID
					p.patch(env, wire.SettingHelperTTSVoice, v.ID)
				}
				c.dialog.Dismiss(gtx)
			}
		}
		c.cancel.Kind, c.cancel.Label = kit.PlaqueQuiet, i18n.T("Cancel")
		return c.dialog.Layout(gtx, th, i18n.Tf("Voice for %s", engineWord(c.engine)),
			func(gtx layout.Context) layout.Dimensions {
				height := min(gtx.Dp(320), len(list)*gtx.Dp(52)+1)
				size := image.Pt(gtx.Constraints.Max.X, height)
				gtx.Constraints = layout.Exact(size)
				c.list.Axis = layout.Vertical
				widgets.Laned(gtx, &c.list, len(list), func(gtx layout.Context, index int) layout.Dimensions {
					v := list[index]
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					note, tone := "", palette.Idle
					if !v.Installed {
						note, tone = i18n.T("Not ready"), palette.Attention
					}
					detail := v.Language
					if v.Why != "" {
						detail = v.Why
					} else if v.Default {
						detail = strings.TrimSpace(v.Language + " · " + i18n.T("default"))
					}
					chosen := v.ID == current || current == "" && v.Default
					return chooserRow(gtx, th, &c.rows[index], v.Name, detail, note, tone, chosen, index == 0)
				})
				c.rail.Layout(gtx, th, &c.list.List, len(list))
				return layout.Dimensions{Size: size}
			},
			func(gtx layout.Context) layout.Dimensions { return c.cancel.Layout(gtx, th) },
		)
	})
	return layout.Dimensions{}
}

// layoutLocal is the voice file a person added and the way to add one.
func (p *Page) layoutLocal(env *pages.Env) layout.Widget {
	th, s := env.Th, &p.speech
	return func(gtx layout.Context) layout.Dimensions {
		if s.browse.Clicked(gtx) && env.Choose != nil {
			env.Choose(i18n.T("Choose a Piper voice"), func(path string) { s.file.SetText(path) }, func() {
				s.fileFail = i18n.T("No file chooser answered. Type the path instead.")
			})
		}
		path := strings.TrimSpace(s.file.Text())
		if (s.add.Clicked(gtx) || submitted(gtx, &s.file.Editor)) && !s.fileBusy {
			switch {
			case path == "" || !filepath.IsAbs(path) || !strings.HasSuffix(path, ".onnx"):
				s.fileFail = i18n.T("A voice is the full path of a Piper .onnx file, with its .onnx.json beside it.")
			default:
				s.fileBusy, s.fileFail = true, ""
				conn.Call(env.Conn, wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: path}, func(v wire.HelperVoice, err error) {
					s.fileBusy = false
					if err != nil {
						s.fileFail = sentence(err)
						return
					}
					s.file.SetText("")
					env.Toast(i18n.Tf("Added the voice %s.", v.Name))
					p.reload(env)
				})
			}
		}
		var added []wire.HelperVoice
		for _, v := range p.d.voices.Voices {
			if v.Local {
				added = append(added, v)
			}
		}
		if len(s.removes) < len(added) {
			s.removes = append(s.removes, make([]kit.IconPlaque, len(added)-len(s.removes))...)
		}
		s.fileRow.Title, s.fileRow.Stacked, s.fileRow.NoReset = i18n.T("Your own voice"), true, true
		s.fileRow.Detail = i18n.T("Any Piper .onnx voice file. Oni reads with it where it lies and never copies it.")
		s.file.Label = i18n.T("Voice file")
		s.file.Mono, s.file.Placeholder = true, "/home/you/voices/en_US-amy-medium.onnx"
		s.browse.Kind, s.browse.Label, s.browse.Icon = kit.PlaqueLine, i18n.T("Browse"), look.Icon.FolderOpen
		s.add.Kind, s.add.Label, s.add.Busy = widgets.Primary(path != ""), i18n.T("Add voice"), s.fileBusy
		var rows []layout.Widget
		for index, v := range added {
			index, v := index, v
			remove := &s.removes[index]
			if remove.Clicked(gtx) {
				conn.Call(env.Conn, wire.OpHelperVoiceRemove, wire.HelperVoiceRemoveArgs{ID: v.ID}, func(_ wire.Empty, err error) {
					if err != nil {
						s.fileFail = sentence(err)
						return
					}
					p.reload(env)
				})
			}
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				remove.Icon, remove.Kind, remove.Small = look.Icon.Delete, kit.PlaqueQuiet, true
				remove.Description = i18n.Tf("Forget the voice %s", v.Name)
				return listRow(gtx, th, index == 0,
					line(th, th.T.Row, th.R.Fg, v.Name), line(th, mono(th, 11), th.R.Fg2, v.Path),
					func(gtx layout.Context) layout.Dimensions { return remove.Layout(gtx, th) })
			})
		}
		return column(gtx, func(gtx layout.Context) layout.Dimensions {
			return s.fileRow.Layout(gtx, th, func(gtx layout.Context) layout.Dimensions {
				return column(gtx,
					func(gtx layout.Context) layout.Dimensions { return s.file.Layout(gtx, th) },
					gap(th.Sp.S2),
					beside(th.Sp.S2,
						func(gtx layout.Context) layout.Dimensions { return s.browse.Layout(gtx, th) },
						func(gtx layout.Context) layout.Dimensions { return widgets.Action(gtx, th, &s.add) },
					),
					fault(th, s.fileFail),
				)
			})
		}, func(gtx layout.Context) layout.Dimensions {
			if len(rows) == 0 {
				return layout.Dimensions{}
			}
			return column(gtx, append([]layout.Widget{gap(th.Sp.S2)}, rows...)...)
		})
	}
}

// hostOf is the host a voice server's address names.
func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Host
}

var _ = slices.Contains[[]string]
