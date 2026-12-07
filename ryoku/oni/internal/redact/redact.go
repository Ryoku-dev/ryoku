// Package redact takes secrets out of text Oni keeps or shows: the request
// log, activity snippets and error messages. It works by shape alone, so it
// runs without the store unlocked, and every pattern is an RE2 expression,
// so a pass is linear in the length of the text.
package redact

import (
	"regexp"
	"strings"
)

// Mark replaces each secret.
const Mark = "[redacted]"

var (
	privateKey = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----(?:.*?-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|.*)`)

	// a header line keeps its name and loses its whole value, scheme included
	header = regexp.MustCompile(`(?i)\b((?:proxy-)?authorization|x-api-key)(["']?[ \t]*:[ \t]*["']?)[^"'\r\n]+`)

	bearer = regexp.MustCompile(`\b([Bb]earer[ \t]+)([A-Za-z0-9._~+/=-]{8,})`)

	urlCredential = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^\s/:@]+:[^\s/@]+@`)

	// the name must end with the secret word, so max_tokens and tokenizer
	// stay as they are while refresh_token and AWS_SECRET_ACCESS_KEY go; a
	// slash before it is a path such as /etc/passwd, not a name
	assignment = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_./-])(["']?[A-Za-z0-9_.-]*(?:password|passwd|secret|token|api[-_]?key|apikey|access[-_]?key|secret[-_]?key|private[-_]?key|credentials?)["']?[ \t]*[:=][ \t]*)("(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|[^\s,;&}"'\]]+)`)

	jwt = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]{4,}\.[A-Za-z0-9_-]*`)

	// shapes whose prefix alone names them
	exactToken = regexp.MustCompile(`\b(?:oni-[A-Za-z2-7]{32}|AKIA[A-Z0-9]{16}|sk-ant-[A-Za-z0-9_-]{16,}|github_pat_[A-Za-z0-9_]{20,}|xox[baprs]-[A-Za-z0-9-]{10,})\b`)

	// shapes whose prefix is also the start of ordinary words, kept only
	// when the rest holds a digit as a random key all but always does
	looseToken = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{16,}|glpat-[A-Za-z0-9_-]{16,}|AIza[A-Za-z0-9_-]{20,}|hf_[A-Za-z0-9]{16,}|emb_[A-Za-z0-9_-]{16,}|gsk_[A-Za-z0-9]{16,}|[sr]k_live_[A-Za-z0-9]{16,}|npm_[A-Za-z0-9]{16,}|xapp-[A-Za-z0-9-]{16,})`)
)

// Text returns s with every secret-shaped part replaced with Mark: private
// key blocks, Authorization and x-api-key header values, bearer tokens,
// passwords in URLs, the value of an assignment to a secret-sounding name,
// JSON web tokens and provider keys known by their prefix. Prose, paths,
// git hashes and UUIDs are left alone.
func Text(s string) string {
	if s == "" {
		return s
	}
	if strings.Contains(s, "PRIVATE KEY") {
		s = privateKey.ReplaceAllLiteralString(s, Mark)
	}
	var b strings.Builder
	b.Grow(len(s))
	for {
		line, rest, more := strings.Cut(s, "\n")
		b.WriteString(scrubLine(line))
		if !more {
			return b.String()
		}
		b.WriteByte('\n')
		s = rest
	}
}

// scrubLine runs each pattern only on a line holding a literal it needs.
// The expressions are linear but carry a large constant per byte, and most
// lines of a log hold none of these literals.
func scrubLine(line string) string {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "authorization") || strings.Contains(lower, "x-api-key") {
		line = header.ReplaceAllString(line, "${1}${2}"+Mark)
	}
	if strings.Contains(lower, "bearer") {
		line = bearer.ReplaceAllStringFunc(line, func(m string) string {
			parts := bearer.FindStringSubmatch(m)
			if !strings.ContainsAny(parts[2], "0123456789._~+/=-") {
				return m
			}
			return parts[1] + Mark
		})
	}
	if strings.Contains(line, "://") {
		line = urlCredential.ReplaceAllString(line, "${1}"+Mark+"@")
	}
	if containsAny(lower, secretWords) {
		line = assignment.ReplaceAllStringFunc(line, func(m string) string {
			parts := assignment.FindStringSubmatch(m)
			if strings.HasPrefix(strings.TrimLeft(parts[3], `"'`), "[redacted") {
				return m
			}
			return parts[1] + parts[2] + Mark
		})
	}
	if strings.Contains(line, "eyJ") {
		line = jwt.ReplaceAllLiteralString(line, Mark)
	}
	if containsAny(line, exactPrefixes) {
		line = exactToken.ReplaceAllLiteralString(line, Mark)
	}
	if containsAny(line, loosePrefixes) {
		line = looseToken.ReplaceAllStringFunc(line, func(m string) string {
			if strings.ContainsAny(m[strings.IndexAny(m, "-_")+1:], "0123456789") {
				return Mark
			}
			return m
		})
	}
	return line
}

var (
	secretWords   = []string{"passw", "secret", "token", "key", "credential"}
	exactPrefixes = []string{"oni-", "AKIA", "sk-ant-", "github_pat_", "xox"}
	loosePrefixes = []string{"sk-", "gh", "glpat-", "AIza", "hf_", "emb_", "gsk_", "k_live_", "npm_", "xapp-"}
)

func containsAny(s string, literals []string) bool {
	for _, literal := range literals {
		if strings.Contains(s, literal) {
			return true
		}
	}
	return false
}
