package helper

import (
	"errors"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"ryoku/oni/internal/redact"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// excerptsMax is how many excerpts are kept; the oldest go first.
const excerptsMax = 500

// clean scrubs Kura secrets out of text and redacts what looks like a
// secret, for anything written to disk. ok is false when Kura could not
// check it.
func (s *Service) clean(text string) (string, bool) {
	if text == "" {
		return "", true
	}
	scrubbed := s.o.Scrub(text)
	if scrubbed == "" && strings.TrimSpace(text) != "" {
		return "", false
	}
	return redact.Text(scrubbed), true
}

var errKuraLocked = wire.NewError(wire.CodeLocked, "Kura is locked, so Oni cannot check this text for secrets before keeping it. Unlock Kura and try again.")

// Actions is the whole menu: the built-in rows with the person's
// rewritten prompts, then the saved ones.
func (s *Service) Actions() (wire.HelperActionsResult, error) {
	saved, err := s.loadSaved()
	if err != nil {
		return wire.HelperActionsResult{}, err
	}
	return wire.HelperActionsResult{Actions: append(Menu(s.settings().Prompts), saved...)}, nil
}

func (s *Service) loadSaved() ([]wire.HelperAction, error) {
	s.files.Lock()
	defer s.files.Unlock()
	return s.loadSavedLocked()
}

func (s *Service) loadSavedLocked() ([]wire.HelperAction, error) {
	var list []wire.HelperAction
	err := settings.ReadFile(s.actionsPath(), &list)
	if errors.Is(err, os.ErrNotExist) {
		return []wire.HelperAction{}, nil
	}
	if err != nil {
		return nil, wire.NewError(wire.CodeUnavailable, "Oni could not read the saved actions.")
	}
	for i := range list {
		list[i].Kind = wire.HelperKindSaved
		list[i].Options = []string{}
		list[i].Class = wire.HelperClassStandard
	}
	return list, nil
}

func (s *Service) savedAction(id string) (wire.HelperAction, error) {
	list, err := s.loadSaved()
	if err != nil {
		return wire.HelperAction{}, err
	}
	if i := slices.IndexFunc(list, func(a wire.HelperAction) bool { return a.ID == id }); i >= 0 {
		return list[i], nil
	}
	return wire.HelperAction{}, wire.NewError(wire.CodeNotFound, "Oni Helper has no such action.")
}

// SaveAction keeps a typed question as a menu row, or with an ID changes
// that saved row in place.
func (s *Service) SaveAction(args wire.HelperActionSaveArgs) (wire.HelperAction, error) {
	if !s.settings().On {
		return wire.HelperAction{}, off()
	}
	if _, ok := builtin(args.ID); ok {
		return wire.HelperAction{}, wire.NewError(wire.CodeInvalid, "A built-in action is not saved; rewrite its prompt instead.")
	}
	title := oneLine(args.Title, TitleMax)
	prompt := strings.TrimSpace(args.Prompt)
	if title == "" || prompt == "" {
		return wire.HelperAction{}, wire.NewError(wire.CodeInvalid, "A saved action needs a name and a question.")
	}
	if len(prompt) > PromptMax || !utf8.ValidString(prompt) {
		return wire.HelperAction{}, wire.NewError(wire.CodeTooLarge, "The question is too long to save.")
	}
	mode := args.Mode
	switch mode {
	case "":
		mode = wire.HelperModeBoth
	case wire.HelperModeRead, wire.HelperModeWrite, wire.HelperModeBoth:
	default:
		return wire.HelperAction{}, wire.NewError(wire.CodeInvalid, "A saved action is for reading, writing or both.")
	}
	var ok bool
	if title, ok = s.clean(title); !ok {
		return wire.HelperAction{}, errKuraLocked
	}
	if prompt, ok = s.clean(prompt); !ok {
		return wire.HelperAction{}, errKuraLocked
	}
	a := wire.HelperAction{
		ID: "saved-" + newID(), Title: title, Icon: "saved", Mode: mode, Kind: wire.HelperKindSaved,
		Prompt: prompt, Options: []string{}, Class: wire.HelperClassStandard,
	}
	s.files.Lock()
	defer s.files.Unlock()
	list, err := s.loadSavedLocked()
	if err != nil {
		return wire.HelperAction{}, err
	}
	if args.ID != "" {
		i := slices.IndexFunc(list, func(old wire.HelperAction) bool { return old.ID == args.ID })
		if i < 0 {
			return wire.HelperAction{}, wire.NewError(wire.CodeNotFound, "Oni Helper has no such action.")
		}
		a.ID = args.ID
		list[i] = a
		if err := settings.WriteFile(s.actionsPath(), list); err != nil {
			return wire.HelperAction{}, wire.NewError(wire.CodeUnavailable, "Oni could not save the action.")
		}
		return a, nil
	}
	if len(list) >= SavedMax {
		return wire.HelperAction{}, wire.NewError(wire.CodeTooLarge, "Oni Helper keeps at most 64 saved actions. Remove one first.")
	}
	list = append(list, a)
	if err := settings.WriteFile(s.actionsPath(), list); err != nil {
		return wire.HelperAction{}, wire.NewError(wire.CodeUnavailable, "Oni could not save the action.")
	}
	return a, nil
}

// RemoveAction removes a saved action; a built-in one cannot be removed.
func (s *Service) RemoveAction(id string) error {
	if _, ok := builtin(id); ok {
		return wire.NewError(wire.CodeInvalid, "A built-in action cannot be removed; unpin it instead.")
	}
	s.files.Lock()
	defer s.files.Unlock()
	list, err := s.loadSavedLocked()
	if err != nil {
		return err
	}
	n := len(list)
	list = slices.DeleteFunc(list, func(a wire.HelperAction) bool { return a.ID == id })
	if len(list) == n {
		return wire.NewError(wire.CodeNotFound, "Oni Helper has no such action.")
	}
	if err := settings.WriteFile(s.actionsPath(), list); err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not remove the action.")
	}
	return nil
}

// Keep keeps a piece of text, scrubbed and redacted, newest first.
func (s *Service) Keep(args wire.HelperKeepArgs) (wire.HelperExcerpt, error) {
	if !s.settings().On {
		return wire.HelperExcerpt{}, off()
	}
	if strings.TrimSpace(args.Text) == "" {
		return wire.HelperExcerpt{}, wire.NewError(wire.CodeInvalid, "Select some text to keep.")
	}
	if len(args.Text) > TextMax || !utf8.ValidString(args.Text) {
		return wire.HelperExcerpt{}, wire.NewError(wire.CodeTooLarge, "The selected text is too long to keep.")
	}
	text, ok := s.clean(args.Text)
	if !ok {
		return wire.HelperExcerpt{}, errKuraLocked
	}
	src := wire.HelperSource{App: oneLine(args.Source.App, contextMax), URL: oneLine(args.Source.URL, contextMax), Title: oneLine(args.Source.Title, contextMax)}
	for _, f := range []*string{&src.App, &src.URL, &src.Title} {
		if *f, ok = s.clean(*f); !ok {
			return wire.HelperExcerpt{}, errKuraLocked
		}
	}
	e := wire.HelperExcerpt{ID: newID(), Text: text, Source: src, At: s.o.Now().UnixMilli()}
	s.files.Lock()
	defer s.files.Unlock()
	list, err := s.loadExcerptsLocked()
	if err != nil {
		return wire.HelperExcerpt{}, err
	}
	list = append([]wire.HelperExcerpt{e}, list...)
	if len(list) > excerptsMax {
		list = list[:excerptsMax]
	}
	if err := settings.WriteFile(s.excerptsPath(), list); err != nil {
		return wire.HelperExcerpt{}, wire.NewError(wire.CodeUnavailable, "Oni could not keep the excerpt.")
	}
	return e, nil
}

// Excerpts returns every kept excerpt, newest first.
func (s *Service) Excerpts() (wire.HelperExcerptsResult, error) {
	s.files.Lock()
	defer s.files.Unlock()
	list, err := s.loadExcerptsLocked()
	return wire.HelperExcerptsResult{Excerpts: list}, err
}

// RemoveExcerpt removes one excerpt.
func (s *Service) RemoveExcerpt(id string) error {
	s.files.Lock()
	defer s.files.Unlock()
	list, err := s.loadExcerptsLocked()
	if err != nil {
		return err
	}
	n := len(list)
	list = slices.DeleteFunc(list, func(e wire.HelperExcerpt) bool { return e.ID == id })
	if len(list) == n {
		return wire.NewError(wire.CodeNotFound, "Oni Helper has no such excerpt.")
	}
	if err := settings.WriteFile(s.excerptsPath(), list); err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not remove the excerpt.")
	}
	return nil
}

func (s *Service) loadExcerptsLocked() ([]wire.HelperExcerpt, error) {
	var list []wire.HelperExcerpt
	err := settings.ReadFile(s.excerptsPath(), &list)
	if errors.Is(err, os.ErrNotExist) {
		return []wire.HelperExcerpt{}, nil
	}
	if err != nil {
		return nil, wire.NewError(wire.CodeUnavailable, "Oni could not read the kept excerpts.")
	}
	if list == nil {
		list = []wire.HelperExcerpt{}
	}
	return list, nil
}
