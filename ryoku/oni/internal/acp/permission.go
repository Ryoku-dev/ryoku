package acp

import (
	"slices"

	"ryoku/oni/wire"
)

// Verdicts are the approval answers that match the options a permission
// request offers: once for allow_once, always for allow_always, and deny,
// which is always there so nobody is left without a way to refuse. The
// harness, not Oni, remembers an "always" answer.
func Verdicts(opts []PermissionOption) []string {
	out := []string{}
	if slices.ContainsFunc(opts, func(o PermissionOption) bool { return o.Kind == AllowOnce }) {
		out = append(out, wire.VerdictOnce)
	}
	if slices.ContainsFunc(opts, func(o PermissionOption) bool { return o.Kind == AllowAlways }) {
		out = append(out, wire.VerdictAlways)
	}
	return append(out, wire.VerdictDeny)
}

// VerdictOf is the approval answer an option stands for.
func VerdictOf(kind string) string {
	switch kind {
	case AllowOnce:
		return wire.VerdictOnce
	case AllowAlways:
		return wire.VerdictAlways
	}
	return wire.VerdictDeny
}

// OptionFor is the option that carries verdict: the matching kind first,
// then its nearest neighbour. A deny with no reject option offered has no
// option, and the request is cancelled instead.
func (p *PermissionCall) OptionFor(verdict string) (PermissionOption, bool) {
	switch verdict {
	case wire.VerdictOnce, wire.VerdictSession:
		return p.Option(AllowOnce, AllowAlways)
	case wire.VerdictAlways:
		return p.Option(AllowAlways, AllowOnce)
	}
	return p.Option(RejectOnce, RejectAlways)
}

// Answer answers p with verdict, or cancels it when no option carries it,
// and returns the option chosen, empty when cancelled.
func (p *PermissionCall) Answer(verdict string) (string, error) {
	opt, ok := p.OptionFor(verdict)
	if !ok {
		return "", p.Cancel()
	}
	return opt.OptionID, p.Select(opt.OptionID)
}
