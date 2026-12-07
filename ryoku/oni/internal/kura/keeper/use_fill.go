package keeper

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"ryoku/oni/internal/kura/connect"
	"ryoku/oni/internal/kura/fill"
	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

var fillFields = []string{wire.FieldUsername, wire.FieldPassword, wire.FieldCode, wire.FieldBoth}

// useFill types a login into the focused window once the decision allows
// it there.
func (k *Keeper) useFill(c opmux.Call) (any, error) {
	var a wire.LinkUseFillArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	field := a.Field
	if field == "" {
		field = wire.FieldPassword
	}
	if !slices.Contains(fillFields, field) {
		return nil, invalidArgs("A login field is username, password, code or both.")
	}
	k.begin()
	defer k.end()
	who := requesterLabel(a.Requester)
	v, gen, err := k.ensureUnlocked(c.Context(), who, a.Login, "")
	if err != nil {
		return nil, err
	}
	ctx, done := bound(c.Context(), gen)
	defer done()

	item, err := findItem(v, a.Login, store.KindLogin)
	if err != nil {
		return nil, storeError(err)
	}
	focus, err := k.focused(ctx)
	if err != nil {
		return nil, err
	}
	window := shownText(focus.AppID, 120)
	if focus.Title != "" {
		window = "\"" + shownText(focus.Title, 120) + "\" (" + window + ")"
	}
	passwordField := focus.PasswordField != nil && *focus.PasswordField
	typesPassword := field == wire.FieldPassword || field == wire.FieldBoth
	u := &use{
		kind:      useFill,
		requester: a.Requester,
		target:    focus.AppID,
		summary:   "Type the " + fieldWords(field) + " of " + item.Name + " into " + window,
		title:     who + " wants to type the " + fieldWords(field) + " of " + item.Name + " into " + window,
		options:   []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictDeny},
		bindTo: func(store.Item) (store.Binding, error) {
			return store.Binding{Kind: store.BindWindow, AppID: focus.AppID, Title: focus.Title}, nil
		},
		// A session grant for a fill covers the window it was given for:
		// the same window id, app and process, under the binding's title
		// rule. It skips the click only when nothing could land somewhere
		// the person never saw: the step that types the password needs the
		// focus to report a password field right before it. For a password
		// fill that step is the first, so the fact is needed now; for both
		// fields it is checked again after the user name and Tab, and the
		// fill stops there without it. The user name and the one-time code
		// normally go into plain text fields, so a grant covers them in the
		// same window without that fact. In every other case the person is
		// asked again, with the warning an unknown field kind carries.
		noGrant: field == wire.FieldPassword && !passwordField,
		grantFor: func(b store.Binding) string {
			return shownText("window "+focus.ID+" pid "+strconv.Itoa(focus.Pid)+" "+bindingTarget(b), 240)
		},
	}
	u.detail = []string{"Window: " + window}
	if !passwordField {
		u.detail = append(u.detail, "Oni cannot tell that the focused field takes a password.")
		if typesPassword {
			u.risk = "high"
		}
	}
	in := involved{item: item}
	if b, ok := store.MatchWindow(item, focus.AppID, focus.Title); ok {
		in.binding = &b
	}
	u.items = []involved{in}
	verdict, err := k.decide(ctx, v, u)
	if err != nil {
		k.record(v, u, verdict, outcomeOf(err))
		return nil, useError(ctx, err, nil)
	}
	approved := approvedWindow{focus: focus, binding: u.items[0].binding, needPasswordField: verdict == verdictGrant}
	if err := k.typeLogin(ctx, v, item, field, approved); err != nil {
		k.record(v, u, verdict, "failed")
		return nil, err
	}
	k.record(v, u, verdict, "ok")
	return wire.Empty{}, nil
}

func (k *Keeper) focused(ctx context.Context) (wire.WindowFocusResult, error) {
	var focus wire.WindowFocusResult
	if err := k.control.call(ctx, wire.OpWindowFocus, wire.Empty{}, &focus); err != nil {
		return wire.WindowFocusResult{}, err
	}
	if focus.AppID == "" {
		return wire.WindowFocusResult{}, wire.NewError(wire.CodeUnavailable, "Oni cannot tell which window has the keyboard, so nothing was typed.")
	}
	return focus, nil
}

// approvedWindow is the window a fill was approved for: the focus at the
// time, the binding whose title rule it matched, if any, and whether it
// went through on a standing grant, which holds for the password only in
// a password field.
type approvedWindow struct {
	focus             wire.WindowFocusResult
	binding           *store.Binding
	needPasswordField bool
}

// holds reports whether now is still the approved window: the same window
// id when the compositor gives one, the same app id and process, and a
// title that keeps to the binding's rule, or the very title approved when
// the fill was allowed once without a binding.
func (w approvedWindow) holds(now wire.WindowFocusResult) bool {
	if (w.focus.ID != "" || now.ID != "") && now.ID != w.focus.ID {
		return false
	}
	if now.AppID != w.focus.AppID || now.Pid != w.focus.Pid {
		return false
	}
	if w.binding == nil {
		return now.Title == w.focus.Title
	}
	return strings.Contains(strings.ToLower(now.Title), strings.ToLower(w.binding.Title))
}

// typeLogin computes the keystrokes and hands them to onid-keyboard on its
// stdin, one step at a time, asking before each step which window has the
// keyboard and stopping when it is no longer the approved one. Every copy
// of a value is wiped before it returns.
func (k *Keeper) typeLogin(ctx context.Context, v *store.Vault, item store.Item, field string, window approvedWindow) error {
	login, err := v.Login(item.Name)
	if err != nil {
		return storeError(err)
	}
	defer login.Wipe()
	if login.Item.ID != item.ID {
		return storeError(store.ErrNotFound)
	}
	var code []byte
	if field == wire.FieldCode {
		text, _, err := k.otpCode(login)
		if err != nil {
			return err
		}
		code = []byte(text)
		defer clear(code)
	}
	steps, err := fill.Sequence(field, login.Username, login.Password, code)
	if err != nil {
		return wire.NewError(wire.CodeNotFound, err.Error())
	}
	scrub := textScrubber([]connect.Secret{
		{Name: item.Name, Value: login.Password},
		{Name: item.Name, Value: login.Username},
		{Name: item.Name, Value: code},
	})
	typer := fill.Typer{Helper: k.cfg.keyboard}
	var typed []string
	for i, step := range steps {
		isPassword := step.Key == "" && (field == wire.FieldPassword || (field == wire.FieldBoth && i == 2))
		now, err := k.focused(ctx)
		switch {
		case err != nil:
		case !window.holds(now):
			err = denied("The focused window changed before the login could be typed, so nothing was typed.")
		case isPassword && window.needPasswordField && (now.PasswordField == nil || !*now.PasswordField):
			err = denied("The focused field does not report that it takes a password, so the password was not typed without asking. Fill it again to be asked.")
		}
		if err != nil {
			if len(typed) > 0 {
				return denied("The fill stopped after " + strings.Join(typed, " and ") + " had been typed, because the focused window or field changed, so the rest was not typed.")
			}
			return err
		}
		if step.Key != "" {
			err = typer.Key(ctx, step.Key)
		} else {
			err = typer.Type(ctx, step.Text)
		}
		if err != nil {
			return useError(ctx, err, scrub)
		}
		typed = append(typed, stepWords(field, step, len(typed)))
	}
	return nil
}

// stepWords names a typed step for people, never by its text.
func stepWords(field string, step fill.Step, index int) string {
	switch {
	case step.Key != "":
		return "the " + step.Key + " key"
	case field == wire.FieldBoth && index == 0:
		return "the user name"
	case field == wire.FieldBoth:
		return "the password"
	}
	return "the " + fieldWords(field)
}

// otpCode is a login's current one-time code, made with the seed's own
// algorithm, digits and period, and the seconds it stays valid.
func (k *Keeper) otpCode(login store.LoginSecret) (string, int, error) {
	if len(login.Seed) == 0 || login.Item.OTP == nil {
		return "", 0, wire.NewError(wire.CodeNotFound, login.Item.Name+" has no one-time code.")
	}
	params := *login.Item.OTP
	now := k.cfg.now()
	text, err := fill.Code(fill.Seed{Key: login.Seed, Algorithm: params.Algorithm, Digits: params.Digits, Period: params.Period}, now)
	if err != nil {
		return "", 0, wire.NewError(wire.CodeInvalid, err.Error())
	}
	period := int64(params.Period)
	return text, int(period - now.Unix()%period), nil
}

func fieldWords(field string) string {
	switch field {
	case wire.FieldUsername:
		return "user name"
	case wire.FieldCode:
		return "one-time code"
	case wire.FieldBoth:
		return "user name and password"
	}
	return "password"
}
