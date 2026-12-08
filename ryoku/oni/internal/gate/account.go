package gate

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/internal/gate/ledger"
	"ryoku/oni/internal/gate/proto"
	"ryoku/oni/internal/llm"
	"ryoku/oni/internal/redact"
	"ryoku/oni/wire"
)

// Row statuses beside an HTTP status code.
const (
	statusOK        = "ok"
	statusCancelled = "cancelled"
	// statusClosed is the HTTP status logged for a client that went away.
	statusClosed = 499
)

// Bounds on what a row keeps of text a client or provider chose, so no row
// and no event about one grows with what was sent.
const (
	maxName   = 256
	maxReason = 300
)

// clip cuts s to at most n bytes, on a character boundary.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// reasonText is a reason as a row keeps it: one line, without secrets,
// within maxReason. It is cut before redacting too, so a huge reason costs
// no more than a short one.
func reasonText(s string) string {
	s = clip(s, 16*maxReason)
	return clip(redact.Text(strings.Join(strings.Fields(s), " ")), maxReason)
}

// reasonPassthrough is the reason of a request the harness's own host
// answered with the harness's own sign-in.
const reasonPassthrough = "passed through with the harness's own sign-in"

// account books one request: one ledger row, and the hourly counters the
// router did not already update.
type account struct {
	g         *Gate
	client    string
	protocol  proto.Kind
	requested string
	stream    bool
	started   time.Time
	// note is added to the row's reason, as when a fallback answered.
	note string
	// saved is the bytes the savers took out; ttfb is when the first byte
	// of the answer left, from the start.
	saved int
	ttfb  time.Duration
}

func (g *Gate) newAccount(c client, kind proto.Kind) *account {
	return &account{g: g, client: c.id, protocol: kind, started: g.now()}
}

// refused books a request the Gate answered with a problem before any
// provider was asked.
func (a *account) refused(requested string, p proto.Problem) {
	if requested != "" {
		a.requested = requested
	}
	a.book(ledger.Row{Status: strconv.Itoa(problemStatus(p)), Reason: p.Message},
		ledger.Key{Client: a.client}, ledger.Counts{Requests: 1, Failures: 1})
}

// routed books a routed request. Unless no attempt was made, the router
// already counted it.
func (a *account) routed(final llm.Final, t *tracker, lossy []string, p *proto.Problem, closed bool) {
	provider, model, attempts, _ := t.snapshot()
	row := ledger.Row{Provider: provider, Model: model, Attempts: attempts, Status: statusOK, Reason: final.Reason}
	if p == nil && !closed {
		row.Provider, row.Model = final.Provider, strings.TrimPrefix(final.Model, final.Provider+"/")
		row.Attempts = final.Attempts
		row.Input, row.Output = int64(final.Usage.Input), int64(final.Usage.Output)
		row.CacheRead, row.CacheWrite = int64(final.Usage.CacheRead), int64(final.Usage.CacheWrite)
		if left := a.g.leftOut(row.Provider, a.protocol, lossy); left != "" {
			row.Reason = joinReason(row.Reason, left)
		}
	}
	switch {
	case closed:
		row.Status, row.Reason = statusCancelled, "the client went away"
	case p != nil:
		row.Status, row.Reason = strconv.Itoa(problemStatus(*p)), p.Message
	}
	counts := ledger.Counts{Saved: savedTokens(a.saved)}
	if attempts == 0 {
		counts.Requests = 1
		if p != nil || closed {
			counts.Failures = 1
		}
	}
	a.book(row, ledger.Key{Client: a.client, Provider: row.Provider, Model: row.Model}, counts)
}

// passed books a pass-through request, which no router counted. The row
// names the model the request carried; the hourly counters keep every
// pass-through model of a host under one key, since a client may name any
// model it likes and each name would be a counter kept for 400 days.
func (a *account) passed(provider string, status int, final llm.Final, closed bool) {
	row := ledger.Row{
		Provider: provider, Model: a.requested, Attempts: 1, Status: statusOK, Reason: reasonPassthrough, Passthrough: true,
		Input: int64(final.Usage.Input), Output: int64(final.Usage.Output),
		CacheRead: int64(final.Usage.CacheRead), CacheWrite: int64(final.Usage.CacheWrite),
	}
	counts := ledger.Counts{
		Requests: 1, Input: row.Input, Output: row.Output, CacheRead: row.CacheRead, CacheWrite: row.CacheWrite,
		Saved: savedTokens(a.saved),
	}
	switch {
	case closed:
		row.Status, counts.Failures = statusCancelled, 1
	case status >= 400:
		row.Status, counts.Failures = strconv.Itoa(status), 1
	}
	if a.ttfb > 0 && counts.Failures == 0 {
		counts.TTFBSum, counts.TTFBCount = a.ttfb.Milliseconds(), 1
	}
	a.book(row, ledger.Key{Client: a.client, Provider: provider, Model: ledger.OtherSeries}, counts)
}

// book writes the row and counts and tells subscribers.
func (a *account) book(row ledger.Row, key ledger.Key, counts ledger.Counts) {
	now := a.g.now()
	row.Time, row.Client, row.Protocol, row.Requested = a.started, a.client, string(a.protocol), clip(a.requested, maxName)
	row.Duration = now.Sub(a.started)
	row.Stream, row.Saved, row.TTFB = a.stream, int64(a.saved), a.ttfb
	row.Provider, row.Model = clip(row.Provider, maxName), clip(row.Model, maxName)
	row.Reason = reasonText(joinReason(row.Reason, a.note))
	if counts != (ledger.Counts{}) {
		_ = a.g.ledger.Count(now, key, counts)
	}
	_ = a.g.ledger.Append(row)
	if a.g.opts.Notify != nil {
		a.g.notify(wire.TopicUsage, a.g.wireRow(row, a.g.names()))
	}
}

// leftOut says what a translated request lost, empty when the provider
// spoke the client's own protocol or nothing was lost.
func (g *Gate) leftOut(providerID string, kind proto.Kind, lossy []string) string {
	if len(lossy) == 0 {
		return ""
	}
	protocol := proto.Chat
	if p, ok := g.table().Find(providerID); ok {
		protocol = p.Protocol
	}
	if protocol == kind {
		return ""
	}
	return fmt.Sprintf("translated from %s, which left out %s", kind, strings.Join(lossy, ", "))
}

func joinReason(reason, more string) string {
	switch {
	case more == "":
		return reason
	case reason == "":
		return more
	}
	return reason + "; " + more
}

// savedTokens is the savers' estimate: a token for every four bytes.
func savedTokens(bytes int) int64 {
	return int64(bytes / 4)
}

// problemStatus is the HTTP status a problem is answered with.
func problemStatus(p proto.Problem) int {
	if p.Status != 0 {
		return p.Status
	}
	switch p.Code {
	case proto.CodeAuth:
		return http.StatusUnauthorized
	case proto.CodeNotFound:
		return http.StatusNotFound
	case proto.CodeTooLarge:
		return http.StatusRequestEntityTooLarge
	case proto.CodeRateLimit:
		return http.StatusTooManyRequests
	case proto.CodeUnavailable, proto.CodeLocked:
		return http.StatusServiceUnavailable
	case proto.CodeUpstream:
		return 502
	case proto.CodeInternal:
		return http.StatusInternalServerError
	}
	return http.StatusBadRequest
}

// wireRow is a ledger row as the app reads it.
func (g *Gate) wireRow(row ledger.Row, names nameBook) wire.RequestRow {
	out := wire.RequestRow{
		ID: strconv.FormatInt(row.Time.UnixNano(), 36), Time: row.Time.UnixMilli(), Client: row.Client,
		Harness: g.harnessOf(row.Client), Protocol: row.Protocol, Requested: row.Requested,
		Provider: row.Provider, Model: row.Model, Reason: row.Reason, Attempts: row.Attempts,
		Input: int(row.Input), Output: int(row.Output), CacheRead: int(row.CacheRead), CacheWrite: int(row.CacheWrite),
		DurationMs: int(row.Duration.Milliseconds()), Stream: row.Stream, Saved: int(savedTokens(int(row.Saved))),
		TTFBMs: int(row.TTFB.Milliseconds()), Passthrough: row.Passthrough,
	}
	switch {
	case row.Model != "":
		model := row.Model
		if row.Provider != "" && !strings.HasPrefix(model, row.Provider+"/") {
			model = row.Provider + "/" + model
		}
		out.ModelName, out.ProviderName = names.of(model)
	case row.Provider != "":
		_, out.ProviderName = names.of(row.Provider)
	}
	switch row.Status {
	case statusOK:
		out.Status = http.StatusOK
	case statusCancelled:
		out.Status = statusClosed
	default:
		out.Status, _ = strconv.Atoi(row.Status)
	}
	if out.Status >= 400 || out.Status == 0 {
		out.Error = row.Reason
	}
	return out
}
