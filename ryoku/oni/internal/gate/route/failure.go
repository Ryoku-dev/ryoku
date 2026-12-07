package route

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/internal/gate/local"
	"ryoku/oni/internal/redact"
)

// maxProviderText is how much of a provider's own message is ever shown or
// kept.
const maxProviderText = 300

// providerText is a provider's own message as Oni may show or keep it: on
// one line, with every secret-shaped part taken out, and cut to
// maxProviderText. A provider may quote the key it refused, or the prompt.
func providerText(s string) string {
	s = redact.Text(strings.Join(strings.Fields(s), " "))
	if len(s) > maxProviderText {
		s = strings.ToValidUTF8(s[:maxProviderText], "")
	}
	return s
}

// upstreamError is a provider's refusal: its status and its message as the
// codec read it from the error body. text is kept whole only to classify
// the refusal; Error shows it as providerText.
type upstreamError struct {
	status int
	text   string
	// code is the error's machine-readable code or type from the body
	// (OpenAI "code" or "type", Anthropic "error.type"), empty when it
	// has none.
	code       string
	retryAfter time.Duration
}

func (e *upstreamError) Error() string {
	if text := providerText(e.text); text != "" {
		return text
	}
	return fmt.Sprintf("the provider answered HTTP %d", e.status)
}

// streamError is a provider's answer that broke after the provider took
// the request; its message may be the provider's own.
type streamError struct{ err error }

func (e *streamError) Error() string { return providerText(e.err.Error()) }
func (e *streamError) Unwrap() error { return e.err }

// cleanError is any failure on its way to the caller, its text made safe to
// show and keep.
type cleanError struct{ err error }

func (e *cleanError) Error() string { return providerText(e.err.Error()) }
func (e *cleanError) Unwrap() error { return e.err }

// renderError is a request the codec could not build for a provider; the
// same codec cannot build it for any other provider either.
type renderError struct{ err error }

func (e *renderError) Error() string { return e.err.Error() }
func (e *renderError) Unwrap() error { return e.err }

type failureKind int

const (
	failureFatal failureKind = iota
	failureAuth
	failureRate
	failureCredit
	failureModel
	failureContext
	failureUpstream
	failureRender
)

// failureClass is how a failed attempt is handled: what it rests and for
// how long, and the reason recorded with it.
type failureClass struct {
	kind     failureKind
	duration time.Duration
	reason   string
}

// badKeyRest is how long a provider whose key was refused rests; replacing
// the key clears it.
const badKeyRest = 10 * time.Minute

// maxRetryAfter bounds how long a provider's own Retry-After may rest it.
const maxRetryAfter = time.Hour

// classifyFailure is how err, a failed attempt at model, is handled.
func classifyFailure(err error, model string, now time.Time) failureClass {
	var render *renderError
	if errors.As(err, &render) {
		return failureClass{kind: failureRender, reason: "request not expressible"}
	}
	if _, ok := errors.AsType[*local.RefusedError](err); ok {
		// nothing was sent; another provider may answer instead
		return failureClass{kind: failureUpstream, duration: 2 * time.Minute, reason: "something else listens at its address"}
	}
	status, text, code := 0, "", ""
	var retryAfter time.Duration
	var upstream *upstreamError
	if errors.As(err, &upstream) {
		status, text, code, retryAfter = upstream.status, upstream.text, strings.ToLower(upstream.code), upstream.retryAfter
	}
	lower := strings.ToLower(text)
	if lower == "" && err != nil {
		lower = strings.ToLower(err.Error())
	}
	if invalidCredential(status, lower) {
		return failureClass{kind: failureAuth, duration: badKeyRest, reason: "bad key"}
	}
	// A provider's words may repeat what the client sent (a field or model
	// name it refused), so they only say what kind of limit was hit when
	// the status already says it is one; otherwise a client could rest a
	// provider for everyone.
	limited := status == http.StatusPaymentRequired || status == http.StatusForbidden || status == http.StatusTooManyRequests
	if limited && dailyQuota(lower) {
		utc := now.UTC()
		midnight := time.Date(utc.Year(), utc.Month(), utc.Day()+1, 0, 0, 0, 0, time.UTC)
		return failureClass{kind: failureRate, duration: midnight.Sub(utc), reason: "daily quota"}
	}
	if status == http.StatusPaymentRequired || limited && strings.Contains(lower, "credit") && (strings.Contains(lower, "exhaust") || strings.Contains(lower, "insufficient") || strings.Contains(lower, "balance")) {
		return failureClass{kind: failureCredit, duration: 24 * time.Hour, reason: "out of credit"}
	}
	if status == http.StatusTooManyRequests || limited && (strings.Contains(lower, "rate limit") || strings.Contains(lower, "too many requests")) {
		duration := time.Minute
		if retryAfter > 0 {
			duration = retryAfter
		}
		return failureClass{kind: failureRate, duration: duration, reason: "rate limit"}
	}
	if modelMissing(status, lower, code, strings.ToLower(model)) {
		return failureClass{kind: failureModel, duration: 24 * time.Hour, reason: "model missing"}
	}
	if status == http.StatusRequestEntityTooLarge || strings.Contains(lower, "context length") || strings.Contains(lower, "context window") || strings.Contains(lower, "too many tokens") || strings.Contains(lower, "exceeds the available context size") {
		return failureClass{kind: failureContext, reason: "context too long"}
	}
	if status >= 500 || transportFailure(err) || strings.Contains(lower, "empty completion") {
		return failureClass{kind: failureUpstream, duration: 2 * time.Minute, reason: "upstream fault"}
	}
	var stream *streamError
	if errors.As(err, &stream) {
		// the provider accepted the request, so a stream that breaks before
		// it shows anything is the provider's fault, not the request's
		return failureClass{kind: failureUpstream, duration: 2 * time.Minute, reason: "upstream fault"}
	}
	return failureClass{kind: failureFatal, reason: "request refused"}
}

// modelMissing says a refusal means the model does not exist or this
// endpoint does not serve it, so the next model may answer: a 404 or 410,
// or a 400, 403 or 422 whose code says so (OpenAI model_not_found,
// Anthropic not_found_error) or whose message names the model with words
// saying it is unknown, missing or not served. A message must name the
// model because a provider's words may repeat what the client sent.
func modelMissing(status int, lower, code, model string) bool {
	switch status {
	case http.StatusNotFound, http.StatusGone:
		return true
	case http.StatusBadRequest, http.StatusForbidden, http.StatusUnprocessableEntity:
	default:
		return false
	}
	if code == "model_not_found" || code == "not_found_error" {
		return true
	}
	if model == "" || !strings.Contains(lower, model) {
		return false
	}
	for _, marker := range []string{
		"not found", "does not exist", "doesn't exist", "unknown model", "no such model", "invalid model",
		"not a model", "not a valid model", "not served", "not serve", "not available", "unavailable", "not supported by this endpoint",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func invalidCredential(status int, lower string) bool {
	if status == http.StatusUnauthorized {
		return true
	}
	if status != http.StatusForbidden {
		return false
	}
	for _, marker := range []string{"invalid key", "invalid api key", "invalid_api_key", "invalid-api-key", "api key is invalid", "api_key_invalid", "invalid token", "authentication failed", "unauthorized key"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func dailyQuota(lower string) bool {
	daily := strings.Contains(lower, "daily") || strings.Contains(lower, "per day") || strings.Contains(lower, "per-day") || strings.Contains(lower, "today")
	quota := strings.Contains(lower, "quota") || strings.Contains(lower, "limit") || strings.Contains(lower, "allocation") || strings.Contains(lower, "exhaust") || strings.Contains(lower, "used up")
	return daily && quota
}

func transportFailure(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, errStreamIdle) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	lower := strings.ToLower(err.Error())
	for _, marker := range []string{"timeout", "connection reset", "connection refused", "broken pipe", "unexpected eof", "no such host", "network is unreachable", "tls:", "server sent goaway"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

// parseRetryAfter reads Retry-After as seconds or a date, at most
// maxRetryAfter.
func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds > 0 {
		return time.Duration(min(seconds, int64(maxRetryAfter/time.Second))) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil && at.After(now) {
		return min(at.Sub(now), maxRetryAfter)
	}
	return 0
}
