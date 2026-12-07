package helper

import (
	"strings"

	"ryoku/oni/internal/llm"
	"ryoku/oni/wire"
)

// seedMax bounds the thread handed to a chat; the chat takes more, but a
// first message this long is already more than anyone reads back.
const seedMax = 128 << 10

// Continue opens an Ask chat on the person's Oni harness, seeded with the
// run's thread, and returns its id. The harness answers the seed at once:
// an unanswered last question, or a short word that it has the context.
func (s *Service) Continue(runID string) (wire.HelperContinueResult, error) {
	if !s.settings().On {
		return wire.HelperContinueResult{}, off()
	}
	if s.o.Chats == nil {
		return wire.HelperContinueResult{}, wire.NewError(wire.CodeUnavailable, "Ryoni chats are not available.")
	}
	s.mu.Lock()
	var t *thread
	for _, th := range s.threads {
		if th.id == runID || th.last == runID || th.running == runID {
			t = th
			break
		}
	}
	if t == nil {
		s.mu.Unlock()
		return wire.HelperContinueResult{}, wire.NewError(wire.CodeNotFound, "This answer is no longer kept. Start again from the selection.")
	}
	if t.running != "" {
		s.mu.Unlock()
		return wire.HelperContinueResult{}, wire.NewError(wire.CodeBusy, "Oni Helper is still answering. Wait for it or stop it.")
	}
	seed, title := t.seed(), t.title()
	t.used = s.o.Now()
	s.mu.Unlock()

	info, err := s.o.Chats.New(wire.ChatNewArgs{Kind: wire.ChatKindAsk, Title: title, Origin: "helper"})
	if err != nil {
		return wire.HelperContinueResult{}, err
	}
	if _, err := s.o.Chats.Prompt(wire.ChatPromptArgs{ID: info.ID, Text: seed}); err != nil {
		return wire.HelperContinueResult{}, err
	}
	return wire.HelperContinueResult{Chat: info.ID}, nil
}

// title names the chat after the action and the start of the selection.
func (t *thread) title() string {
	head := oneLine(t.text, 60)
	if head == "" {
		return "Oni Helper: " + t.action.Title
	}
	return t.action.Title + ": " + head
}

// seed is the thread written out for the harness. The fences and their
// rule come along, so the selection stays data in the chat too.
func (t *thread) seed() string {
	var b strings.Builder
	b.WriteString("This conversation continues from Oni Helper, where I worked on some text I selected. Here is what happened so far.\n\n")
	for _, m := range t.messages {
		switch m.Role {
		case llm.RoleSystem:
			b.WriteString("Oni Helper's rule:\n" + m.Content + "\n\n")
		case llm.RoleUser:
			b.WriteString("I asked:\n" + m.Content + "\n\n")
		case llm.RoleAssistant:
			b.WriteString("Oni Helper answered:\n" + m.Content + "\n\n")
		}
	}
	if t.messages[len(t.messages)-1].Role == llm.RoleUser {
		b.WriteString("My last question has no answer yet: answer it now, with your tools if they help.")
	} else {
		b.WriteString("Reply in one short sentence that you have this context; my next message continues from here.")
	}
	seed := b.String()
	if len(seed) > seedMax {
		// the start holds the selection; the end holds where things stand
		seed = seed[:seedMax/2] + "\n\n[...]\n\n" + seed[len(seed)-seedMax/2:]
		seed = strings.ToValidUTF8(seed, "")
	}
	return seed
}
