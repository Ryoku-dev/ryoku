package chat

import (
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/symbols"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/protocol"
)

// Thread is what a page knows of a harness chat beyond its transcript: who
// answers in it, the chats its harness started, and the chats that sent it
// messages. A chat on onid sets it every frame; a preview session leaves it
// zero and draws as it always did.
type Thread struct {
	// Harness names who answers, as a question card says it: "Claude Code asks".
	Harness string
	// Children are the chats this chat's harness started, oldest first. Each
	// stands in the stream where the notice that it started stands.
	Children []ChildCard
	// Titles names other chats by id, for a task another chat sent.
	Titles map[string]string
	// ReadOnly says the chat may only read, which its task card says.
	ReadOnly bool
	// Forkable puts Fork under every finished answer.
	Forkable bool
}

// ChildCard is a chat this chat's harness started, as its card in the
// parent's stream shows it.
type ChildCard struct {
	ID    string
	Title string
	// State is the word the list and the Inbox use for it: "Working, 2 / 5".
	State string
	Tone  palette.Tone
	// Running offers Stop on the card.
	Running bool
}

// SetThread hands the view what the page knows of the chat; see Thread.
func (v *View) SetThread(thread Thread) { v.ensureState().thread = thread }

var (
	childIcon = kit.Icon(symbols.SmartToy)
	openIcon  = kit.Icon(symbols.OpenInNew)
)

// childNotices maps the rows that tell a child chat started to the child
// they tell, in the order both came: onid writes one notice per child.
func (state *viewState) childNotices(model *modelState) map[int]int {
	if len(state.thread.Children) == 0 {
		return nil
	}
	at := make(map[int]int, len(state.thread.Children))
	next := 0
	for index := range model.rows {
		row := &model.rows[index]
		if row.kind == rowNotice && row.notice.Kind == protocol.NoticeChild && next < len(state.thread.Children) {
			at[index] = next
			next++
		}
	}
	state.childrenShown = next
	return at
}

// a task another chat sent stands as a card of its own and not as the reader's words, because they are not the reader's
func (state *viewState) layoutTaskCard(gtx layout.Context, th *look.Theme, user protocol.UserData, key string) layout.Dimensions {
	from := state.thread.Titles[user.From]
	if from == "" {
		from = i18n.T("another chat")
	}
	return state.rise("task:"+key).Layout(gtx, th, key, 8, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return state.slab(gtx, th, th.Sp.S3, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			head := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return head.Layout(gtx,
						layout.Rigid(look.IconWidget(childIcon, 14, th.R.Gold)),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return kit.LayoutSpacedCaps(gtx, th.Theme, th.T.Caption, th.R.Gold, .06, i18n.Tf("Task from «%s»", from))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !state.thread.ReadOnly {
								return layout.Dimensions{}
							}
							return lockedTag(gtx, th, i18n.T("Read-only"))
						}),
					)
				}),
				layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return state.selectable(gtx, th, "task:"+key, th.T.Body, th.R.Fg, user.Text)
				}),
			)
		})
	})
}

// lockedTag is a small outlined word with a lock, for a limit the reader cannot change here.
func lockedTag(gtx layout.Context, th *look.Theme, word string) layout.Dimensions {
	record := op.Record(gtx.Ops)
	dimensions := layout.Inset{Top: 3, Bottom: 3, Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(look.IconWidget(look.Icon.Lock, 12, th.R.Fg2)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
			layout.Rigid(kit.RawText(th.Theme, th.T.Caption, th.R.Fg2, word)),
		)
	})
	call := record.Stop()
	kit.SlabOutline(gtx, th.Theme, image.Rectangle{Max: dimensions.Size}, gtx.Dp(th.Cut.Small))
	call.Add(gtx.Ops)
	return dimensions
}

// the card of a chat this chat's harness started: its title and state, Open, and Stop while it runs
func (state *viewState) layoutChildCard(gtx layout.Context, th *look.Theme, card ChildCard, key string) layout.Dimensions {
	return state.rise("child:"+card.ID).Layout(gtx, th, card.ID, 8, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return state.tonedSlab(gtx, th, card.Tone, th.Sp.S3, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			children := []layout.FlexChild{
				layout.Rigid(look.IconWidget(childIcon, 18, th.R.Fg2)),
				layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Label, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, card.Title)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.Label{Style: th.T.Caption, Color: th.R.Fg3, MaxLines: 1}.Layout(gtx, th.Theme, i18n.T("Child chat")+"  ·  "+card.State)
						}),
					)
				}),
			}
			if card.Running {
				children = append(children,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						dims, clicked := state.icon(gtx, th, key+":stop", look.Icon.Stop, i18n.Tf("Stop «%s»", card.Title))
						if clicked {
							state.act(Action{Kind: ActStopChat, Value: card.ID})
						}
						return dims
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
				)
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				plaque := state.plaque(key + ":open")
				plaque.Kind, plaque.Small, plaque.Label, plaque.Icon = kit.PlaqueTonal, true, i18n.T("Open"), openIcon
				if plaque.Clicked(gtx) {
					state.act(Action{Kind: ActOpenChat, Value: card.ID})
				}
				return plaque.Layout(gtx, th.Theme)
			}))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

// the children no notice tells stand under the last turn, so none of them is ever missing from the stream
func (state *viewState) layoutUntoldChildren(gtx layout.Context, th *look.Theme) layout.Dimensions {
	rest := state.thread.Children[min(state.childrenShown, len(state.thread.Children)):]
	if len(rest) == 0 {
		return layout.Dimensions{}
	}
	children := make([]layout.FlexChild, 0, 2*len(rest))
	for index, card := range rest {
		children = append(children,
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return state.layoutChildCard(gtx, th, card, "child:untold:"+strconv.Itoa(index))
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// forkHint says what a fork from this answer copies: onid copies a harness's session exactly only at its last finished turn
func forkHint(last bool) string {
	if last {
		return i18n.T("Fork from this answer · exact copy where the harness can make one")
	}
	return i18n.T("Fork from this answer · summary of the chat up to here")
}

// the actions under a finished answer of a harness chat: copy, fork with what it copies, quote
func (state *viewState) layoutThreadActions(gtx layout.Context, th *look.Theme, block blockContext, key string) layout.Dimensions {
	text := answerText(block.model, block.index)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims, clicked := state.icon(gtx, th, key+":copy", look.Icon.Copy, i18n.T("Copy answer"))
			if clicked {
				state.act(Action{Kind: ActCopy, Value: text})
			}
			return dims
		}),
		layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout),
	}
	// a quick question on a harness is asked again, compared across models and shared as it always was
	if block.info.Kind == protocol.KindAsk {
		retry := retryAction(block.model, block.index, block.row.turn.number)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims, clicked := state.icon(gtx, th, key+":retry", look.Icon.Retry, i18n.T("Ask again"))
			if clicked {
				state.act(retry)
			}
			return dims
		}), layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout))
	}
	if state.thread.Forkable {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			plaque := state.plaque(key + ":fork")
			plaque.Kind, plaque.Small, plaque.Label, plaque.Icon = kit.PlaqueTonal, true, i18n.T("Fork"), look.Icon.Fork
			if plaque.Clicked(gtx) {
				state.act(Action{Kind: ActFork, Seq: block.row.seq, Turn: block.row.turn.number})
			}
			tip := state.tips[key]
			if tip == nil {
				tip = new(kit.Tooltip)
				state.tips[key] = tip
			}
			return tip.Layout(gtx, th.Theme, forkHint(block.last), func(gtx layout.Context) layout.Dimensions {
				return plaque.Layout(gtx, th.Theme)
			})
		}), layout.Rigid(layout.Spacer{Width: th.Sp.S1}.Layout))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		dims, clicked := state.icon(gtx, th, key+":quote", look.Icon.Quote, i18n.T("Quote in the reply"))
		if clicked && strings.TrimSpace(text) != "" {
			state.act(Action{Kind: ActQuote, Value: text})
		}
		return dims
	}))
	children = append(children, state.layoutTurnPlaques(gtx, th, block, key)...)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

// asksLabel is the head of a harness's question card: "Claude Code asks".
func asksLabel(harness string) string {
	if harness == "" {
		return i18n.T("Needs you")
	}
	return i18n.Tf("%s asks", harness)
}

// a harness waiting on the reader: the last card in the stream, in the amber of something with a deadline in the reader's hands,
// its answers as buttons with the likely one filled, and for a question the line that says a typed answer counts as much
func (state *viewState) layoutQuestionCard(gtx layout.Context, th *look.Theme, data protocol.PermissionData, asked time.Time) layout.Dimensions {
	waited := ""
	if !asked.IsZero() {
		minutes := int(gtx.Now.Sub(asked) / time.Minute)
		if minutes < 1 {
			waited = i18n.T("waiting since just now")
		} else {
			waited = i18n.Tf("waiting %d min", minutes)
		}
		// the words change once a minute, so one frame a minute is all the card asks for
		gtx.Execute(op.InvalidateCmd{At: asked.Add(time.Duration(minutes+1) * time.Minute)})
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return state.tonedSlab(gtx, th, palette.Attention, th.Sp.S4, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(look.IconWidget(look.Icon.Warning, 14, th.R.Amber)),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return kit.LayoutSpacedCaps(gtx, th.Theme, th.T.Caption, th.R.Amber, .06, asksLabel(state.thread.Harness))
					}),
					layout.Rigid(kit.RawText(th.Theme, th.T.MonoSm, th.R.Fg3, waited)),
				)
			}),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Rigid(look.Paragraph(th, th.T.Title, th.R.Fg, data.Title)),
		}
		if data.Input != "" {
			input, _ := firstLines(data.Input, 6)
			children = append(children,
				layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return state.selectable(gtx, th, "permission:"+data.Request+":input", th.T.Mono, th.R.Fg2, input)
				}),
			)
		}
		children = append(children,
			layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return state.layoutPermissionActions(gtx, th, data) }),
		)
		if data.Kind == protocol.PermissionQuestion {
			children = append(children,
				layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
				layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, i18n.T("Or type your own answer below. Enter sends it."))),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}
