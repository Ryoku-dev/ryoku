package demo

import (
	"encoding/base32"
	"fmt"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"ryoku/oni/wire"
)

// secret is a stored item with the values only the keeper holds.
type secret struct {
	wire.Item
	value, password, seed string
}

// kuraState is the keeper: the sealed store and what unlocks it. It answers
// as the real keeper's admin handlers do, sentence for sentence.
type kuraState struct {
	exists, locked, autoUnlock, promptOpen bool
	passphrase, recovery                   string
	options                                wire.KuraOptions
	// epoch moves on every lock, which ends every connection's proof at once.
	epoch  uint64
	items  []*secret
	sets   []wire.Set
	grants []wire.KuraGrant
	// events is newest first.
	events []wire.KuraEvent
	// failures counts the wrong passphrases and recovery codes of every
	// connection together; only a right one clears them. waitUntil is when
	// the keeper takes another try, and it moves further off with each
	// wrong try after the third.
	failures  int
	waitUntil time.Time
	// fromBackup and changed are what a real keeper reports of the file:
	// its main copy could not be read, or it is not the one last used here.
	// changed clears once the passphrase has opened it.
	fromBackup bool
	changed    string
	// failing names the ops a test told to fail.
	failing map[string]bool
}

// The keeper's limits and names.
const (
	maxValue      = 64 << 10
	maxAttempts   = 3
	keepEvents    = 2000
	adminLabel    = "ryoni-app"
	verdictAdmin  = "admin"
	maxIdle       = 24 * 60
	minPassphrase = 8
)

// What the keeper does after wrong tries: the third and each one after it
// makes every check wait, the wait doubling from kuraRefusal up to
// kuraLongestWait.
const (
	kuraRefusal     = 30 * time.Second
	kuraLongestWait = 15 * time.Minute
)

// States the demo's Kura can also start in, all locked: the main file could
// not be read, so the backup copy opens; the file is another Kura than the
// one last opened here; the file is an earlier save than the last one made
// here.
const (
	KuraBackup = "backup"
	KuraOther  = "other"
	KuraOlder  = "older"
)

var (
	itemNameRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
	kuraSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	headerRE   = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]{1,64}$")
	queryRE    = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,64}$`)
	appIDRE    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,254}$`)
	hostRE     = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:[0-9]{1,5})?$`)
)

// demoPrograms are programs the demo's items are bound to, with whether the
// keeper would pin them. They count as installed on every machine, so the
// demo behaves the same wherever it runs.
var demoPrograms = map[string]bool{
	"/usr/bin/psql": false, "/usr/bin/rclone": false, "/usr/bin/npm": false, "/usr/bin/gh": false,
	"/usr/bin/node": false, "/usr/bin/redis-cli": false, "/home/ana/.local/bin/stripe": true,
}

func (k *kuraState) lock() {
	if k.exists {
		k.locked = true
	}
	k.epoch++
}

// item finds a stored item by name, whatever the lock: the keeper itself
// always knows what it holds.
func (k *kuraState) item(name string) *secret {
	for _, it := range k.items {
		if it.Name == name {
			return it
		}
	}
	return nil
}

func (k *kuraState) byID(id string) *secret {
	for _, it := range k.items {
		if it.ID == id {
			return it
		}
	}
	return nil
}

// setName resolves what names a set, its name or its id, to its name.
func (k *kuraState) setName(ref string) (string, bool) {
	for _, set := range k.sets {
		if set.Name == ref || set.ID == ref {
			return set.Name, true
		}
	}
	return ref, false
}

// KuraFail makes one Kura admin op answer with the keeper's own failure
// sentence until it is switched off again, so a page's failure state can be
// reached.
func (d *Daemon) KuraFail(op string, on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.kura.failing == nil {
		d.kura.failing = map[string]bool{}
	}
	d.kura.failing[op] = on
}

// KuraEndRefusal ends the wait the keeper imposes after wrong tries. The
// count stays, so the next wrong try waits longer, as it would.
func (d *Daemon) KuraEndRefusal() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.kura.waitUntil = time.Time{}
}

// KuraUnlockElsewhere opens the store without proving anything on a
// connection, as the login keyring or Kura's own window does.
func (d *Daemon) KuraUnlockElsewhere() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.kura.exists || !d.kura.locked {
		return
	}
	d.kura.locked, d.kura.changed = false, ""
	d.kuraEvent("", "unlock", "keyring", "login", "keyring", "ok")
	d.publish(wire.TopicKura, wire.TopicGate, wire.TopicStatus)
}

// kuraPublic is Kura as everyone may see it. The item count is inside the
// seal, so a locked Kura reports none.
func (d *Daemon) kuraPublic() wire.KuraState {
	k := &d.kura
	// the demo's keeper is this process, and the client admits a keeper only at the pid control reports
	st := wire.KuraState{
		Exists: k.exists, Locked: k.locked, AutoUnlock: k.autoUnlock, Running: true, PromptOpen: k.promptOpen,
		LockOnScreen: k.options.LockOnScreen, LockOnSuspend: k.options.LockOnSuspend, IdleMinutes: k.options.IdleMinutes,
		FromBackup: k.fromBackup, Changed: k.changed,
		Pid: os.Getpid(),
	}
	if k.exists && !k.locked {
		st.Items = len(k.items)
	}
	return st
}

// kuraEvent records one use, unlock or change in the keeper's own words: a
// use names its verdict and how it ended, an admin change names what
// changed as its target.
func (d *Daemon) kuraEvent(item, kind, target, requester, verdict, outcome string) {
	at := ms(d.now())
	// a millisecond is a page boundary, so no two events share one
	if len(d.kura.events) > 0 && at <= d.kura.events[0].Time {
		at = d.kura.events[0].Time + 1
	}
	d.kura.events = append([]wire.KuraEvent{{
		Time: at, Item: item, Kind: kind, Target: target, Requester: requester, Verdict: verdict, Outcome: outcome,
	}}, d.kura.events...)
	if len(d.kura.events) > keepEvents {
		d.kura.events = d.kura.events[:keepEvents]
	}
}

func (d *Daemon) note(kind, item, target string) {
	d.kuraEvent(item, kind, target, adminLabel, verdictAdmin, "ok")
}

// proved requires that this connection holds the passphrase's proof.
func (c *call) proved() error {
	if c.peer.side != wire.SideKuraAdmin {
		return nil
	}
	if c.peer.kuraEpoch == 0 || c.peer.kuraEpoch != c.d.kura.epoch {
		return denied("Unlock Kura or prove the passphrase on this connection first.")
	}
	return nil
}

// open requires proof and an unlocked store.
func (c *call) open() error {
	if err := c.proved(); err != nil {
		return err
	}
	if !c.d.kura.exists || c.d.kura.locked {
		return wire.NewError(wire.CodeLocked, "Kura is locked.")
	}
	return nil
}

// check judges one passphrase or recovery code under the keeper's one
// failure counter, which every connection shares. While a wait runs no
// check is made; the third wrong try and each one after it start a wait,
// doubling up to kuraLongestWait; a right one clears the count.
func (d *Daemon) check(right bool, sentence string) error {
	k := &d.kura
	if left := k.waitUntil.Sub(d.now()); left > 0 {
		seconds := int((left + time.Second - 1) / time.Second)
		refusal := wire.NewError(wire.CodeDenied, fmt.Sprintf("The passphrase was wrong too many times. Kura takes no passphrase for another %d seconds.", seconds))
		refusal.Wait = seconds
		return refusal
	}
	if right {
		k.failures, k.waitUntil = 0, time.Time{}
		return nil
	}
	k.failures++
	if k.failures >= maxAttempts {
		wait := kuraRefusal
		for i := maxAttempts; i < k.failures && wait < kuraLongestWait; i++ {
			wait *= 2
		}
		k.waitUntil = d.now().Add(min(wait, kuraLongestWait))
	}
	return denied("%s", sentence)
}

func (d *Daemon) verify(passphrase string) error {
	return d.check(passphrase == d.kura.passphrase, "The passphrase is not right.")
}

// kuraOp registers a Kura admin op. It fails when a test said so.
func kuraOp(op string, run func(c *call) (any, error)) {
	quick(op, func(c *call) (any, error) {
		if c.d.kura.failing[op] {
			return nil, wire.NewError(wire.CodeInternal, "Kura could not finish the request.")
		}
		return run(c)
	})
}

func (d *Daemon) newRecovery() string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	groups := make([]string, 8)
	for g := range groups {
		b := make([]byte, 4)
		for i := range b {
			b[i] = alphabet[d.rng.IntN(len(alphabet))]
		}
		groups[g] = string(b)
	}
	return strings.Join(groups, "-")
}

// sameCode compares a typed recovery code with the stored one the way the
// keeper reads it: case, spaces and dashes do not count.
func sameCode(typed, stored string) bool {
	clean := func(code string) string {
		return strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "\t", "").Replace(code))
	}
	return clean(typed) != "" && clean(typed) == clean(stored)
}

func (d *Daemon) seedKura() {
	failing := d.kura.failing
	start := d.kuraStart()
	if start == KuraFresh {
		d.kura = kuraState{epoch: 1, failing: failing}
		return
	}
	now := d.now()
	day := 24 * time.Hour
	k := &d.kura
	*k = kuraState{
		exists: true, locked: start != KuraOpen, passphrase: Passphrase, recovery: "KURA-DEMO-7Q2M-XH4B-9RTV-C6NP-W3ZK-LD5F",
		options: wire.KuraOptions{LockOnScreen: true, LockOnSuspend: true, IdleMinutes: 30}, epoch: 1, failing: failing,
		fromBackup: start == KuraBackup, changed: map[string]string{KuraOther: wire.KuraChangedOther, KuraOlder: wire.KuraChangedOlder}[start],
		sets: []wire.Set{
			{ID: "set-hyperion", Name: "hyperion", Path: "/home/ana/Work/hyperion"},
			{ID: "set-site", Name: "site", Path: "/home/ana/Work/ryoku-site"},
		},
	}
	host := func(host, mode string, attach wire.Attach, methods ...string) wire.Binding {
		if methods == nil {
			methods = []string{}
		}
		return wire.Binding{ID: d.id("bind"), Kind: "host", Host: host, Mode: mode, Attach: attach, Methods: methods}
	}
	program := func(path, mode string) wire.Binding {
		return wire.Binding{ID: d.id("bind"), Kind: "program", Program: path, Mode: mode, Pinned: demoPrograms[path], Methods: []string{}}
	}
	window := func(app, title string) wire.Binding {
		return wire.Binding{ID: d.id("bind"), Kind: "window", AppID: app, Title: title, Mode: wire.ModeAsk, Methods: []string{}}
	}
	bearer := wire.Attach{Type: "bearer"}
	add := func(kind, name, set, provider, note, value string, age, used time.Duration, uses int, bindings ...wire.Binding) *secret {
		it := &secret{Item: wire.Item{
			ID: d.id("item"), Kind: kind, Name: name, Set: set, Provider: provider, Note: note,
			Created: ms(now.Add(-age)), Updated: ms(now.Add(-age / 2)), Uses: uses, Size: len(value), Bindings: bindings,
		}, value: value}
		if uses > 0 {
			it.LastUsed = ms(now.Add(-used))
		}
		if it.Bindings == nil {
			it.Bindings = []wire.Binding{}
		}
		k.items = append(k.items, it)
		return it
	}
	add("variable", "DATABASE_URL", "hyperion", "", "The staging database.", "postgres://demo:demo@db.lab.example:5432/hyperion", 40*day, 3*time.Hour, 64, program("/usr/bin/psql", wire.ModeAllow))
	add("variable", "REDIS_URL", "hyperion", "", "", "redis://cache.lab.example:6379/0", 40*day, 26*time.Hour, 12)
	add("variable", "R2_ACCESS_KEY_ID", "hyperion", "", "The release bucket.", "demo0access0key0id", 33*day, 5*day, 9, program("/usr/bin/rclone", wire.ModeAsk))
	add("variable", "R2_SECRET_ACCESS_KEY", "hyperion", "", "The release bucket.", "demo0secret0access0key0value0value", 33*day, 5*day, 9, program("/usr/bin/rclone", wire.ModeAsk))
	add("variable", "SENTRY_DSN", "hyperion", "", "", "https://demo@sentry.example/42", 20*day, 0, 0)
	add("variable", "STRIPE_SECRET_KEY", "site", "", "Test mode only.", "sk_test_demo_value_for_the_oni_app", 18*day, 2*day, 21, program("/home/ana/.local/bin/stripe", wire.ModeAsk))
	add("variable", "CLERK_SECRET_KEY", "site", "", "", "sk_test_demo_clerk_value", 18*day, 6*day, 4)
	add("variable", "UMAMI_TOKEN", "site", "", "", "demo-umami-token", 11*day, 0, 0)
	add("variable", "NPM_TOKEN", "", "", "Publishing from this machine.", "npm_demo_token_value", 60*day, 14*day, 3, program("/usr/bin/npm", wire.ModeAsk))

	add("key", "ANTHROPIC_API_KEY", "", "anthropic", "", "sk-ant-demo-key-value-0000", 21*day, 2*time.Minute, 1840, host("api.anthropic.com", wire.ModeAllow, wire.Attach{Type: "header", Name: "X-Api-Key"}))
	add("key", "OPENROUTER_API_KEY", "", "openrouter", "", "sk-or-demo-key-value-0000", 21*day, 3*time.Hour, 412, host("openrouter.ai", wire.ModeAllow, bearer))
	add("key", "CEREBRAS_API_KEY", "", "cerebras", "", "csk-demo-key-value-0000", 19*day, 40*time.Second, 2630, host("api.cerebras.ai", wire.ModeAllow, bearer))
	add("key", "GROQ_API_KEY", "", "groq", "", "gsk_demo_key_value_0000", 19*day, 9*time.Minute, 760, host("api.groq.com", wire.ModeAllow, bearer))
	add("key", "GEMINI_API_KEY", "", "google", "", "AIzaDemoKeyValue0000", 12*day, 5*time.Hour, 233, host("generativelanguage.googleapis.com", wire.ModeAllow, bearer))
	add("key", "GITHUB_TOKEN", "", "github", "Read access to the Ryoku repositories.", "github_pat_demo_value_0000", 50*day, 25*time.Minute, 318,
		host("api.github.com", wire.ModeAsk, bearer, "GET", "POST"), host("models.github.ai", wire.ModeAllow, bearer), program("/usr/bin/gh", wire.ModeAllow))
	lab := host("llm.lab.example", wire.ModeAllow, bearer)
	lab.AllowPrivate = true
	add("key", "LAB_LLM_KEY", "", "custom-lab", "The server under the desk.", "lab-demo-key-value", 8*day, 2*day, 57, lab)
	add("key", "CLOUDFLARE_API_TOKEN", "", "", "Workers and R2 for ryoku.dev.", "cf-demo-token-value-0000", 44*day, 4*day, 38, host("api.cloudflare.com", wire.ModeAsk, wire.Attach{Type: "cloudflare"}))

	login := func(label, username, password, seed, note string, age, used time.Duration, uses int, bindings ...wire.Binding) {
		it := add("login", label, "", "", note, "", age, used, uses, bindings...)
		it.Username, it.password, it.seed, it.HasCode = username, password, seed, seed != ""
		it.Size = len(password)
	}
	login("GitHub", "ryoku-dev", "demo-password-github", "JBSWY3DPEHPK3PXPJBSWY3DP", "", 90*day, 2*day, 14, window("firefox", "GitHub"), window("zen", "GitHub"))
	login("Proxmox", "root@pam", "demo-password-proxmox", "", "The lab hypervisor.", 70*day, 9*day, 6, window("firefox", "Proxmox"))
	login("Cloudflare", "ops@ryoku.example", "demo-password-cloudflare", "KRSXG5CTMVRXEZLUKRSXG5CT", "", 44*day, 4*day, 5, window("firefox", "Cloudflare"))
	d.countSets()

	// a grant ends with its requester's harness session, so only a harness holds one
	k.grants = []wire.KuraGrant{
		{ID: d.id("grant"), Item: "GITHUB_TOKEN", Kind: "http", Target: "api.github.com", Scope: "session", Requester: "omp", Created: ms(now.Add(-25 * time.Minute))},
		{ID: d.id("grant"), Item: "STRIPE_SECRET_KEY", Kind: "run", Target: "/home/ana/.local/bin/stripe", Scope: "session", Requester: "omp", Created: ms(now.Add(-2 * day))},
		{ID: d.id("grant"), Item: "GitHub", Kind: "fill", Target: "firefox GitHub", Scope: "session", Requester: "omp", Created: ms(now.Add(-2 * day))},
	}
	// the Gate's own uses count on the item and leave no event, as in the keeper
	type past struct {
		ago                                             time.Duration
		item, kind, target, requester, verdict, outcome string
	}
	for _, e := range []past{
		{25 * time.Minute, "GITHUB_TOKEN", "http", "api.github.com", "omp", "session", "status 200"},
		{26 * time.Minute, "GITHUB_TOKEN", "run", "/usr/bin/gh", "omp", "allow", "exit 0"},
		{3 * time.Hour, "DATABASE_URL", "run", "/usr/bin/psql", "omp", "allow", "exit 0"},
		{5 * time.Hour, "", "unlock", "passphrase", adminLabel, "passphrase", "ok"},
		{26 * time.Hour, "REDIS_URL", "run", "/usr/bin/redis-cli", "claude", "deny", "denied"},
		{2 * day, "STRIPE_SECRET_KEY", "run", "/home/ana/.local/bin/stripe", "omp", "session", "exit 0"},
		{2 * day, "GitHub", "fill", "firefox", "omp", "session", "ok"},
		{2*day + time.Hour, "GITHUB_TOKEN", "http", "api.github.com", "claude", "once", "status 403"},
		{3 * day, "ANTHROPIC_API_KEY", "reveal", "value", adminLabel, verdictAdmin, "ok"},
		{4 * day, "CLOUDFLARE_API_TOKEN", "http", "api.cloudflare.com", "omp", "once", "status 200"},
		{4 * day, "Cloudflare", "fill", "firefox", "omp", "once", "ok"},
		{5 * day, "R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY", "run", "/usr/bin/rclone", "omp", "once", "exit 0"},
		{6 * day, "CLERK_SECRET_KEY", "run", "/usr/bin/node", "claude", "once", "exit 1"},
		{8 * day, "LAB_LLM_KEY", "change", "item saved", adminLabel, verdictAdmin, "ok"},
		{9 * day, "Proxmox", "fill", "firefox", "omp", "once", "ok"},
		{12 * day, "GITHUB_TOKEN", "http", "api.github.com", "omp", "bind", "status 200"},
		{14 * day, "NPM_TOKEN", "run", "/usr/bin/npm", "omp", "once", "timeout"},
		{21 * day, "", "recovery", "recovery code replaced", adminLabel, verdictAdmin, "ok"},
	} {
		k.events = append(k.events, wire.KuraEvent{
			Time: ms(now.Add(-e.ago)), Item: e.item, Kind: e.kind, Target: e.target, Requester: e.requester,
			Verdict: e.verdict, Outcome: e.outcome,
		})
	}
}

// countSets keeps each set's variable count true.
func (d *Daemon) countSets() {
	for i := range d.kura.sets {
		d.kura.sets[i].Items = 0
		for _, it := range d.kura.items {
			if it.Set == d.kura.sets[i].Name {
				d.kura.sets[i].Items++
			}
		}
	}
}

func (d *Daemon) set(name string) *wire.Set {
	for i := range d.kura.sets {
		if d.kura.sets[i].Name == name {
			return &d.kura.sets[i]
		}
	}
	return nil
}

func controlRune(r rune) bool { return r < 0x20 || r == 0x7f }

// oneLine reports text of at most limit characters with no control character.
func oneLine(text string, limit int) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= limit && !strings.ContainsFunc(text, controlRune)
}

func checkItemName(name string) error {
	if !itemNameRE.MatchString(name) {
		return invalid("%q is not a valid name: use capitals, digits and _, starting with a capital, two to 64 characters, such as GITHUB_TOKEN.", name)
	}
	return nil
}

func checkSetName(name string) error {
	if !kuraSlugRE.MatchString(name) {
		return invalid("%q is not a valid set name: use lower-case letters, digits, dot, dash and _, at most 64 characters.", name)
	}
	return nil
}

// secretText keeps what a request header or a keyboard can carry.
func secretText(value, what string) error {
	switch {
	case value == "":
		return invalid("The %s is empty.", what)
	case len(value) > maxValue:
		return invalid("The %s may be at most 64 KiB.", what)
	case !utf8.ValidString(value) || strings.ContainsFunc(value, controlRune):
		return invalid("The %s holds a line break or another control character, which cannot be sent or typed.", what)
	}
	return nil
}

// seedText checks a one-time code seed or an otpauth link the way the store
// does and returns the seed as base32 text.
func seedText(input string) (string, error) {
	text := strings.TrimSpace(input)
	algorithm, digits, period := "SHA1", 6, 30
	if strings.HasPrefix(strings.ToLower(text), "otpauth:") {
		u, err := url.Parse(text)
		if err != nil || !strings.EqualFold(u.Scheme, "otpauth") {
			return "", invalid("The one-time code link cannot be read.")
		}
		if !strings.EqualFold(u.Host, "totp") {
			return "", invalid("Only time-based one-time codes (otpauth://totp/) are supported.")
		}
		query := u.Query()
		if text = query.Get("secret"); text == "" {
			return "", invalid("The one-time code link has no secret.")
		}
		if alg := query.Get("algorithm"); alg != "" {
			algorithm = strings.ToUpper(strings.ReplaceAll(alg, "-", ""))
		}
		for key, target := range map[string]*int{"digits": &digits, "period": &period} {
			raw := query.Get(key)
			if raw == "" {
				continue
			}
			n, err := strconv.Atoi(raw)
			if err != nil {
				return "", invalid("The one-time code link's %s is not a number.", key)
			}
			*target = n
		}
	}
	switch {
	case !oneOf(algorithm, "SHA1", "SHA256", "SHA512"):
		return "", invalid("A one-time code must use SHA1, SHA256 or SHA512.")
	case digits < 6 || digits > 8:
		return "", invalid("A one-time code must have 6 to 8 digits.")
	case period < 10 || period > 300:
		return "", invalid("A one-time code must last 10 to 300 seconds.")
	}
	clean := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '=' || r == '\t' {
			return -1
		}
		return r
	}, strings.ToUpper(text))
	seed, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
	if err != nil {
		return "", invalid("The one-time code seed is not base32 text.")
	}
	if len(seed) < 10 || len(seed) > 128 {
		return "", invalid("The one-time code seed must be 10 to 128 bytes long.")
	}
	return clean, nil
}

// programAt reports whether a program is at path and whether the keeper
// would pin it: it pins what this user could replace.
func programAt(path string) (pinned, ok bool) {
	if pinned, known := demoPrograms[path]; known {
		return pinned, true
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return false, false
	}
	for at := path; ; at = filepath.Dir(at) {
		if stat, err := os.Lstat(at); err == nil {
			if sys, isStat := stat.Sys().(*syscall.Stat_t); isStat && int(sys.Uid) == os.Getuid() {
				return true, true
			}
			if stat.Mode()&os.ModeSymlink == 0 && syscall.Access(at, 2) == nil {
				return true, true
			}
		}
		if at == "/" {
			return false, true
		}
	}
}

var (
	bindableMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
	ownedHeaders    = []string{"Host", "Content-Length", "Transfer-Encoding", "Connection", "Keep-Alive", "Proxy-Connection", "Te", "Trailer", "Upgrade"}
)

func sameBinding(a, b wire.Binding) bool {
	return a.Kind == b.Kind && a.Mode == b.Mode && a.Host == b.Host && slices.Equal(a.Methods, b.Methods) &&
		a.PathPrefix == b.PathPrefix && a.AllowHTTP == b.AllowHTTP && a.AllowPrivate == b.AllowPrivate &&
		a.Program == b.Program && a.AppID == b.AppID && a.Title == b.Title && a.Attach == b.Attach
}

// checkBindings validates and normalises an item's bindings as the store
// does: only the fields of a binding's kind, repeats dropped, programs pinned.
func (d *Daemon) checkBindings(kind string, in []wire.Binding) ([]wire.Binding, error) {
	if len(in) > 32 {
		return nil, invalid("An item may have at most 32 bindings.")
	}
	allowed := map[string][]string{"variable": {"host", "program"}, "key": {"host", "program"}, "login": {"host", "window"}}[kind]
	out := make([]wire.Binding, 0, len(in))
	for _, b := range in {
		if !slices.Contains(allowed, b.Kind) {
			return nil, invalid("A %s cannot have a %q binding.", kind, b.Kind)
		}
		b.Pinned = false
		hostFields := b.Host != "" || len(b.Methods) > 0 || b.PathPrefix != "" || b.Attach != (wire.Attach{}) || b.AllowHTTP || b.AllowPrivate
		switch b.Kind {
		case "host":
			if b.Program != "" || b.AppID != "" || b.Title != "" {
				return nil, invalid("A host binding takes only a host, methods, a path prefix, how to attach and its mode.")
			}
			if !oneOf(b.Mode, wire.ModeAllow, wire.ModeAsk) {
				return nil, invalid("A binding's mode must be allow or ask.")
			}
			b.Host = strings.ToLower(strings.TrimSpace(b.Host))
			if !hostRE.MatchString(b.Host) {
				return nil, invalid("%q is not a host: write a name such as api.github.com, with :port when it needs one, or *.example.org.", b.Host)
			}
			methods := []string{}
			for _, m := range b.Methods {
				m = strings.ToUpper(strings.TrimSpace(m))
				if !slices.Contains(bindableMethods, m) {
					return nil, invalid("%q is not a method a binding may allow.", m)
				}
				if !slices.Contains(methods, m) {
					methods = append(methods, m)
				}
			}
			b.Methods = methods
			if p := b.PathPrefix; p != "" && (!strings.HasPrefix(p, "/") || len(p) > 512 || strings.ContainsAny(p, "?#\\ ") ||
				!oneLine(p, 512) || slices.Contains(strings.Split(p, "/"), ".") || slices.Contains(strings.Split(p, "/"), "..")) {
				return nil, invalid("A path prefix must start with / and hold no spaces, ?, #, backslashes or . and .. segments.")
			}
			switch a := &b.Attach; a.Type {
			case "":
				return nil, invalid("Say how the value goes on the request: bearer, header, basic, query or cloudflare.")
			case "bearer", "basic", "cloudflare":
				if a.Name != "" || a.Prefix != "" {
					return nil, invalid("%s takes no name or prefix.", a.Type)
				}
			case "header":
				if !headerRE.MatchString(a.Name) {
					return nil, invalid("%q is not a header name.", a.Name)
				}
				a.Name = textproto.CanonicalMIMEHeaderKey(a.Name)
				if slices.Contains(ownedHeaders, a.Name) || strings.HasPrefix(a.Name, "Proxy-") {
					return nil, invalid("Oni sets %s itself, so a binding cannot.", a.Name)
				}
				if !oneLine(a.Prefix, 64) {
					return nil, invalid("A header prefix must be one line of at most 64 characters.")
				}
			case "query":
				if !queryRE.MatchString(a.Name) {
					return nil, invalid("%q is not a query parameter name.", a.Name)
				}
				if a.Prefix != "" {
					return nil, invalid("A query parameter takes no prefix.")
				}
			default:
				return nil, invalid("%q is not a way to attach a value: use bearer, header, basic, query or cloudflare.", a.Type)
			}
			if kind == "login" && b.Attach.Type != "basic" {
				return nil, invalid("A login goes on a request only as basic authentication.")
			}
		case "program":
			if hostFields || b.AppID != "" || b.Title != "" {
				return nil, invalid("A program binding takes only a program path and its mode.")
			}
			if !oneOf(b.Mode, wire.ModeAllow, wire.ModeAsk) {
				return nil, invalid("A binding's mode must be allow or ask.")
			}
			if !filepath.IsAbs(b.Program) || filepath.Clean(b.Program) != b.Program || !oneLine(b.Program, 4096) {
				return nil, invalid("A program must be named by its full path, such as /usr/bin/gh.")
			}
			pinned, ok := programAt(b.Program)
			if !ok {
				return nil, invalid("There is no program at that path.")
			}
			b.Pinned, b.Methods = pinned, []string{}
		case "window":
			if hostFields || b.Program != "" {
				return nil, invalid("A window binding takes only an app id and a title.")
			}
			if b.Mode == "" {
				b.Mode = wire.ModeAsk
			}
			if b.Mode != wire.ModeAsk {
				return nil, invalid("Filling a login into a window always asks first.")
			}
			if !appIDRE.MatchString(b.AppID) {
				return nil, invalid("%q is not a window app id.", b.AppID)
			}
			if !oneLine(b.Title, 200) {
				return nil, invalid("A window title must be one line of at most 200 characters.")
			}
			b.Methods = []string{}
		}
		if slices.ContainsFunc(out, func(seen wire.Binding) bool { return sameBinding(seen, b) }) {
			continue
		}
		if b.ID == "" || slices.ContainsFunc(out, func(seen wire.Binding) bool { return seen.ID == b.ID }) {
			b.ID = d.id("bind")
		}
		out = append(out, b)
	}
	return out, nil
}

// unique keeps every name findable, as the store does: keys by name,
// variables by set and name, logins by label, and no key sharing a name
// with a variable outside a set.
func (k *kuraState) unique(it *secret) error {
	for _, other := range k.items {
		if other == it || other.Name != it.Name {
			continue
		}
		switch {
		case it.Kind == "login" && other.Kind == "login":
			return invalid("Kura already holds a login labelled %s.", it.Name)
		case it.Kind == "key" && other.Kind == "key":
			return invalid("Kura already holds a key named %s.", it.Name)
		case it.Kind == "variable" && other.Kind == "variable" && it.Set == other.Set:
			if it.Set == "" {
				return invalid("Kura already holds a variable named %s.", it.Name)
			}
			return invalid("The set %s already holds a variable named %s.", it.Set, it.Name)
		case it.Kind != "login" && other.Kind != "login" && it.Kind != other.Kind && it.Set == "" && other.Set == "":
			return invalid("Kura already holds a %s named %s, and both would answer to that name.", other.Kind, it.Name)
		}
	}
	return nil
}

// envPair is one NAME=value line of a .env file.
type envPair struct{ name, value string }

// parseEnv reads a .env file as the store does: blank lines, # comments, an
// optional export, unquoted values, single quotes as written and double
// quotes with escapes. An error names the line and the name, never a value.
func parseEnv(text string) ([]envPair, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var pairs []envPair
	seen := map[string]int{}
	for i := 0; i < len(lines); i++ {
		number := i + 1
		line := strings.TrimLeft(lines[i], " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			line = strings.TrimLeft(rest, " \t")
		}
		name, rest, ok := strings.Cut(line, "=")
		name = strings.TrimRight(name, " \t")
		if !ok {
			return nil, invalid("Line %d is not NAME=value.", number)
		}
		if err := checkItemName(name); err != nil {
			return nil, invalid("Line %d: %s", number, err)
		}
		if first, dup := seen[name]; dup {
			return nil, invalid("Line %d sets %s again; line %d already set it.", number, name, first)
		}
		value, used, problem := envValue(strings.TrimLeft(rest, " \t"), lines[i+1:])
		if problem != "" {
			return nil, invalid("Line %d (%s): %s", number, name, problem)
		}
		seen[name] = number
		pairs = append(pairs, envPair{name: name, value: value})
		i += used
	}
	return pairs, nil
}

// envValue reads one value, taking further lines while a quote is open, and
// returns how many of those lines it used.
func envValue(rest string, more []string) (value string, used int, problem string) {
	if rest == "" {
		return "", 0, ""
	}
	quote := rest[0]
	if quote != '"' && quote != '\'' {
		for _, mark := range []string{" #", "\t#"} {
			if i := strings.Index(rest, mark); i >= 0 {
				rest = rest[:i]
			}
		}
		return strings.TrimRight(rest, " \t"), 0, ""
	}
	var out strings.Builder
	text := rest[1:]
	for {
		for j := 0; j < len(text); j++ {
			c := text[j]
			if c == quote {
				if tail := strings.TrimLeft(text[j+1:], " \t"); tail != "" && !strings.HasPrefix(tail, "#") {
					return "", 0, "text follows the closing quote."
				}
				return out.String(), used, ""
			}
			if c == '\\' && quote == '"' && j+1 < len(text) {
				if plain, ok := map[byte]byte{'n': '\n', 'r': '\r', 't': '\t', '"': '"', '\\': '\\', '$': '$'}[text[j+1]]; ok {
					out.WriteByte(plain)
					j++
					continue
				}
			}
			out.WriteByte(c)
		}
		if used == len(more) {
			return "", 0, "its quote is never closed."
		}
		out.WriteByte('\n')
		text = more[used]
		used++
	}
}

func init() {
	quick(wire.OpKuraState, func(c *call) (any, error) { return c.d.kuraPublic(), nil })

	kuraOp(wire.OpKuraLock, func(c *call) (any, error) {
		d := c.d
		if err := c.proved(); err != nil {
			return nil, err
		}
		d.kura.lock()
		d.publish(wire.TopicKura, wire.TopicGate, wire.TopicStatus)
		return d.kuraPublic(), nil
	})

	slow(wire.OpKuraUnlockPrompt, func(c *call) (any, error) {
		d := c.d
		var err error
		d.locked(func() {
			switch {
			case !d.kura.exists:
				err = notFound("There is no Kura store yet. Set it up in Oni first.")
			case d.kura.promptOpen:
				err = wire.NewError(wire.CodeBusy, "Kura's window is already open.")
			case d.kura.locked:
				d.kura.promptOpen = true
				d.publish(wire.TopicKura, wire.TopicStatus)
			}
		})
		if err != nil {
			return nil, err
		}
		// the demo has no second window, so the person "types" for two paces
		answered := c.wait(2)
		var state wire.KuraState
		d.locked(func() {
			if d.kura.promptOpen {
				d.kura.promptOpen = false
				if answered {
					d.kura.locked, d.kura.changed = false, ""
					d.kuraEvent("", "unlock", "passphrase", adminLabel, "passphrase", "ok")
				}
				d.publish(wire.TopicKura, wire.TopicGate, wire.TopicStatus)
			}
			state = d.kuraPublic()
		})
		return state, nil
	})

	kuraOp(wire.OpKuraInit, func(c *call) (any, error) {
		a, err := args[wire.PassphraseArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if d.kura.exists {
			return nil, invalid("A Kura store already exists here.")
		}
		if utf8.RuneCountInString(a.Passphrase) < minPassphrase {
			return nil, invalid("The passphrase must be at least %d characters long.", minPassphrase)
		}
		d.kura = kuraState{
			exists: true, passphrase: a.Passphrase, recovery: d.newRecovery(), epoch: d.kura.epoch + 1,
			options: wire.KuraOptions{LockOnScreen: true, LockOnSuspend: true},
			failing: d.kura.failing,
		}
		c.peer.kuraEpoch = d.kura.epoch
		d.kuraEvent("", "unlock", "created", adminLabel, "created", "ok")
		d.publish(wire.TopicKura, wire.TopicGate, wire.TopicStatus)
		return wire.RecoveryResult{Recovery: d.kura.recovery}, nil
	})

	kuraOp(wire.OpKuraUnlock, func(c *call) (any, error) {
		a, err := args[wire.KuraUnlockArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if (a.Passphrase == "") == (a.Recovery == "") {
			return nil, invalid("Give either the passphrase or the recovery code.")
		}
		if !d.kura.exists {
			return nil, notFound("There is no Kura store here yet.")
		}
		how := "passphrase"
		switch {
		case !d.kura.locked && a.Passphrase == "":
			return nil, invalid("Kura is already unlocked; prove the passphrase instead of the recovery code.")
		case a.Passphrase != "":
			if err := d.verify(a.Passphrase); err != nil {
				return nil, err
			}
		default:
			if err := d.check(sameCode(a.Recovery, d.kura.recovery), "The recovery code is not right."); err != nil {
				return nil, err
			}
			how = "recovery code"
		}
		was := d.kura.locked
		d.kura.locked, d.kura.changed = false, ""
		c.peer.kuraEpoch = d.kura.epoch
		if was {
			d.kuraEvent("", "unlock", how, adminLabel, how, "ok")
			d.publish(wire.TopicKura, wire.TopicGate, wire.TopicStatus)
		}
		return d.kuraPublic(), nil
	})

	kuraOp(wire.OpKuraAuth, func(c *call) (any, error) {
		a, err := args[wire.PassphraseArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if !d.kura.exists {
			return nil, notFound("There is no Kura store here yet.")
		}
		if err := d.verify(a.Passphrase); err != nil {
			return nil, err
		}
		c.peer.kuraEpoch = d.kura.epoch
		return d.kuraPublic(), nil
	})

	kuraOp(wire.OpKuraPassphrase, func(c *call) (any, error) {
		a, err := args[wire.KuraPassphraseArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		if err := d.verify(a.Current); err != nil {
			return nil, err
		}
		if utf8.RuneCountInString(a.Next) < minPassphrase {
			return nil, invalid("The passphrase must be at least %d characters long.", minPassphrase)
		}
		d.kura.passphrase = a.Next
		d.note("passphrase", "", "passphrase changed")
		return nil, nil
	})

	kuraOp(wire.OpKuraRecovery, func(c *call) (any, error) {
		a, err := args[wire.PassphraseArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		if err := d.verify(a.Passphrase); err != nil {
			return nil, err
		}
		d.kura.recovery = d.newRecovery()
		d.note("recovery", "", "recovery code replaced")
		return wire.RecoveryResult{Recovery: d.kura.recovery}, nil
	})

	kuraOp(wire.OpKuraAutoUnlock, func(c *call) (any, error) {
		a, err := args[wire.KuraAutoUnlockArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		if err := d.verify(a.Passphrase); err != nil {
			return nil, err
		}
		d.kura.autoUnlock = a.On
		target := "off"
		if a.On {
			target = "on"
		}
		d.note("autoUnlock", "", target)
		d.publish(wire.TopicKura, wire.TopicStatus)
		return d.kuraPublic(), nil
	})

	kuraOp(wire.OpKuraOptions, func(c *call) (any, error) {
		if err := c.open(); err != nil {
			return nil, err
		}
		return c.d.kura.options, nil
	})

	kuraOp(wire.OpKuraOptionsSet, func(c *call) (any, error) {
		a, err := args[wire.KuraOptionsSetArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		if a.Options.IdleMinutes < 0 || a.Options.IdleMinutes > maxIdle {
			return nil, invalid("Kura can lock itself after 1 to %d idle minutes, or never with 0.", maxIdle)
		}
		d.kura.options = a.Options
		d.note("options", "", "options changed")
		d.publish(wire.TopicKura, wire.TopicStatus)
		return d.kura.options, nil
	})

	kuraOp(wire.OpKuraItems, func(c *call) (any, error) {
		a, err := args[wire.KuraItemsArgs](c)
		if err != nil {
			return nil, err
		}
		if err := c.open(); err != nil {
			return nil, err
		}
		set, _ := c.d.kura.setName(a.Set)
		query := strings.ToLower(a.Query)
		items := []wire.Item{}
		for _, it := range c.d.kura.items {
			if a.Kind != "" && it.Kind != a.Kind || a.Set != "" && it.Set != set ||
				query != "" && !strings.Contains(strings.ToLower(it.Name), query) {
				continue
			}
			items = append(items, it.Item)
		}
		slices.SortFunc(items, func(x, y wire.Item) int {
			return strings.Compare(x.Kind+"\x00"+x.Set+"\x00"+x.Name, y.Kind+"\x00"+y.Set+"\x00"+y.Name)
		})
		return wire.KuraItemsResult{Items: items}, nil
	})

	kuraOp(wire.OpKuraItemPut, func(c *call) (any, error) {
		a, err := args[wire.KuraItemPutArgs](c)
		if err != nil {
			return nil, err
		}
		d, in := c.d, a.Item
		if err := c.open(); err != nil {
			return nil, err
		}
		saved, err := d.putItem(in)
		if err != nil {
			return nil, err
		}
		d.countSets()
		d.note("change", saved.Name, "item saved")
		d.publish(wire.TopicKura, wire.TopicGate, wire.TopicStatus)
		return saved.Item, nil
	})

	kuraOp(wire.OpKuraItemRemove, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		it := d.kura.byID(a.ID)
		if it == nil {
			return nil, notFound("Kura holds no such item.")
		}
		d.kura.items = slices.DeleteFunc(slices.Clone(d.kura.items), func(other *secret) bool { return other == it })
		d.kura.grants = slices.DeleteFunc(slices.Clone(d.kura.grants), func(g wire.KuraGrant) bool { return g.Item == it.Name })
		d.countSets()
		d.note("change", it.Name, "item removed")
		d.publish(wire.TopicKura, wire.TopicGate, wire.TopicStatus)
		return nil, nil
	})

	kuraOp(wire.OpKuraItemReveal, func(c *call) (any, error) {
		a, err := args[wire.KuraItemRevealArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		if a.Passphrase == "" {
			return nil, denied("Revealing a value needs the passphrase.")
		}
		if err := d.verify(a.Passphrase); err != nil {
			return nil, err
		}
		field := a.Field
		if field == "" {
			field = wire.FieldValue
		}
		if !oneOf(field, wire.FieldValue, wire.FieldUsername, wire.FieldPassword, wire.FieldCode, wire.FieldSeed) {
			return nil, invalid("A field is value, username, password, code or seed.")
		}
		it := d.kura.byID(a.ID)
		if it == nil {
			return nil, notFound("Kura holds no such item.")
		}
		var result wire.KuraItemRevealResult
		switch {
		case field == wire.FieldUsername && it.Kind == "login" && it.Username != "":
			result.Value = it.Username
		case field == wire.FieldValue && it.Kind != "login":
			result.Value = it.value
		case field == wire.FieldPassword && it.Kind == "login":
			result.Value = it.password
		case field == wire.FieldCode && it.Kind == "login" && it.HasCode:
			// six digits that change every thirty seconds, as a real code does; the demo holds no real seed
			const period = 30
			at := d.now().Unix()
			result.Value = fmt.Sprintf("%06d", hashOf(it.seed+strconv.FormatInt(at/period, 10))%1000000)
			result.ValidFor = int(period - at%period)
		// the seed as base32 text, the way it is typed into an authenticator
		case field == wire.FieldSeed && it.Kind == "login" && it.HasCode:
			result.Value = it.seed
		default:
			return nil, notFound("The item has no such field, or it is empty.")
		}
		d.note("reveal", it.Name, field)
		return result, nil
	})

	kuraOp(wire.OpKuraSets, func(c *call) (any, error) {
		if err := c.open(); err != nil {
			return nil, err
		}
		sets := slices.Clone(c.d.kura.sets)
		slices.SortFunc(sets, func(x, y wire.Set) int { return strings.Compare(x.Name, y.Name) })
		return wire.KuraSetsResult{Sets: sets}, nil
	})

	kuraOp(wire.OpKuraSetPut, func(c *call) (any, error) {
		a, err := args[wire.KuraSetPutArgs](c)
		if err != nil {
			return nil, err
		}
		d, in := c.d, a.Set
		if err := c.open(); err != nil {
			return nil, err
		}
		if err := checkSetName(in.Name); err != nil {
			return nil, err
		}
		if in.Path != "" && (!filepath.IsAbs(in.Path) || filepath.Clean(in.Path) != in.Path || !oneLine(in.Path, 4096)) {
			return nil, invalid("A set's directory must be a full path, such as /home/ana/code/web.")
		}
		taken := d.set(in.Name)
		var set *wire.Set
		if in.ID == "" {
			if taken != nil {
				return nil, invalid("There is already a set named %s.", in.Name)
			}
			d.kura.sets = append(d.kura.sets, wire.Set{ID: d.id("set")})
			set = &d.kura.sets[len(d.kura.sets)-1]
		} else {
			i := slices.IndexFunc(d.kura.sets, func(s wire.Set) bool { return s.ID == in.ID })
			if i < 0 {
				return nil, notFound("There is no such set.")
			}
			set = &d.kura.sets[i]
			if taken != nil && taken != set {
				return nil, invalid("There is already a set named %s.", in.Name)
			}
			// a renamed set takes its variables with it
			for _, it := range d.kura.items {
				if it.Set == set.Name {
					it.Set = in.Name
				}
			}
		}
		set.Name, set.Path = in.Name, in.Path
		d.countSets()
		d.note("change", "", "set "+set.Name+" saved")
		return *set, nil
	})

	kuraOp(wire.OpKuraSetRemove, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		name, ok := d.kura.setName(a.ID)
		if !ok {
			return nil, notFound("There is no such set.")
		}
		d.countSets()
		if d.set(name).Items > 0 {
			return nil, invalid("The set %s still holds variables. Remove them or move them to another set first.", name)
		}
		d.kura.sets = slices.DeleteFunc(slices.Clone(d.kura.sets), func(s wire.Set) bool { return s.Name == name })
		d.note("change", "", "set removed")
		return nil, nil
	})

	kuraOp(wire.OpKuraImportEnv, func(c *call) (any, error) {
		a, err := args[wire.KuraImportEnvArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		pairs, err := parseEnv(a.Text)
		if err != nil {
			return nil, err
		}
		set, known := d.kura.setName(a.Set)
		if set != "" && !known {
			if err := checkSetName(set); err != nil {
				return nil, err
			}
		}
		for _, p := range pairs {
			switch {
			case len(p.value) > maxValue:
				return nil, invalid("%s: A value may be at most 64 KiB.", p.name)
			case strings.ContainsRune(p.value, 0):
				return nil, invalid("%s: A variable's value cannot hold a NUL byte.", p.name)
			}
		}
		// the whole import lands or none of it does
		items, sets := slices.Clone(d.kura.items), slices.Clone(d.kura.sets)
		if set != "" && !known {
			d.kura.sets = append(d.kura.sets, wire.Set{ID: d.id("set"), Name: set})
		}
		result := wire.KuraImportEnvResult{Names: []string{}}
		now := ms(d.now())
		for _, p := range pairs {
			i := slices.IndexFunc(d.kura.items, func(it *secret) bool {
				return it.Kind == "variable" && it.Set == set && it.Name == p.name
			})
			var it *secret
			switch {
			case i >= 0 && !a.Overwrite:
				result.Skipped++
				continue
			case i >= 0:
				changed := *d.kura.items[i]
				it = &changed
				d.kura.items[i] = it
				result.Updated++
			default:
				it = &secret{Item: wire.Item{ID: d.id("item"), Kind: "variable", Name: p.name, Set: set, Created: now, Bindings: []wire.Binding{}}}
				d.kura.items = append(d.kura.items, it)
				result.Added++
			}
			it.value, it.Size, it.Updated = p.value, len(p.value), now
			if err := d.kura.unique(it); err != nil {
				d.kura.items, d.kura.sets = items, sets
				return nil, err
			}
			result.Names = append(result.Names, p.name)
		}
		d.countSets()
		d.note("change", "", "variables imported")
		d.publish(wire.TopicKura, wire.TopicStatus)
		return result, nil
	})

	kuraOp(wire.OpKuraExportRefs, func(c *call) (any, error) {
		a, err := args[wire.KuraExportRefsArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		set, _ := d.kura.setName(a.Set)
		if err := checkSetName(set); err != nil {
			return nil, err
		}
		var names []string
		for _, it := range d.kura.items {
			if it.Kind == "variable" && it.Set == set {
				names = append(names, it.Name)
			}
		}
		slices.Sort(names)
		var text strings.Builder
		for _, name := range names {
			fmt.Fprintf(&text, "%s=oni://set/%s/%s\n", name, set, name)
		}
		return wire.Text{Text: text.String()}, nil
	})

	kuraOp(wire.OpKuraGrants, func(c *call) (any, error) {
		if err := c.open(); err != nil {
			return nil, err
		}
		return wire.KuraGrantsResult{Grants: append([]wire.KuraGrant{}, c.d.kura.grants...)}, nil
	})

	kuraOp(wire.OpKuraGrantRevoke, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(d.kura.grants, func(g wire.KuraGrant) bool { return g.ID == a.ID })
		if i < 0 {
			return nil, notFound("There is no such grant.")
		}
		d.kura.grants = slices.Delete(slices.Clone(d.kura.grants), i, i+1)
		d.note("change", "", "grant revoked")
		return nil, nil
	})

	kuraOp(wire.OpKuraEvents, func(c *call) (any, error) {
		a, err := args[wire.EventsArgs](c)
		if err != nil {
			return nil, err
		}
		if err := c.open(); err != nil {
			return nil, err
		}
		if a.Limit <= 0 || a.Limit > keepEvents {
			a.Limit = keepEvents
		}
		events := []wire.KuraEvent{}
		for _, e := range c.d.kura.events {
			if a.Before > 0 && e.Time >= a.Before {
				continue
			}
			if len(events) == a.Limit {
				break
			}
			events = append(events, e)
		}
		return wire.KuraEventsResult{Events: events}, nil
	})

	quick(wire.OpKuraNames, func(c *call) (any, error) {
		d := c.d
		if !d.kura.exists || d.kura.locked {
			return wire.KuraNamesResult{Locked: d.kura.exists, Items: []wire.NameEntry{}}, nil
		}
		out := make([]wire.NameEntry, 0, len(d.kura.items))
		for _, it := range d.kura.items {
			entry := wire.NameEntry{Name: it.Name, Kind: it.Kind, Set: it.Set, Hosts: []string{}, Programs: []string{}, Windows: []string{}}
			for _, b := range it.Bindings {
				switch b.Kind {
				case "host":
					entry.Hosts = append(entry.Hosts, b.Host)
				case "program":
					entry.Programs = append(entry.Programs, b.Program)
				case "window":
					entry.Windows = append(entry.Windows, b.AppID)
				}
			}
			out = append(out, entry)
		}
		return wire.KuraNamesResult{Items: out}, nil
	})

	slow(wire.OpUseHTTP, func(c *call) (any, error) {
		a, err := args[wire.UseHTTPArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		target, perr := url.Parse(a.URL)
		d.locked(func() {
			switch it := d.kura.item(a.Item); {
			case !d.kura.exists || d.kura.locked:
				err = wire.NewError(wire.CodeLocked, "Kura is locked.")
			case it == nil:
				err = notFound("Kura holds no variable or key by that name.")
			case perr != nil || target.Host == "":
				err = invalid("That address is not a URL.")
			case !boundHost(it, target.Hostname()):
				d.kuraEvent(it.Name, "http", target.Hostname(), "demo", "deny", "denied")
				err = denied("The use of %s was denied.", it.Name)
			default:
				it.Uses++
				it.LastUsed = ms(d.now())
				d.kuraEvent(it.Name, "http", target.Hostname(), "demo", "allow", "status 200")
				d.record(wire.Entry{Kind: "use", Title: "Used " + it.Name, Detail: a.Method + " " + target.Hostname(), Outcome: "ok", DurationMs: 212})
			}
		})
		if err != nil {
			return nil, err
		}
		if a.Body {
			for range c.input {
			}
		}
		body := []byte(`{"ok":true,"served_by":"the Oni demo"}` + "\n")
		c.event(wire.EventHead, wire.HeadEvent{Status: 200, Header: map[string][]string{"Content-Type": {"application/json"}}})
		_ = c.conn.WriteChunk(wire.FrameOutput, body)
		return wire.UseHTTPResult{Status: 200, Bytes: int64(len(body))}, nil
	})

	slow(wire.OpUseRun, func(c *call) (any, error) {
		a, err := args[wire.UseRunArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		d.locked(func() {
			switch {
			case len(a.Argv) == 0:
				err = invalid("A run names its program.")
			case !d.kura.exists || d.kura.locked:
				err = wire.NewError(wire.CodeLocked, "Kura is locked.")
			default:
				for _, ref := range a.Env {
					it := d.kura.item(ref.Item)
					if it == nil {
						err = notFound("Kura holds no variable or key by that name.")
						return
					}
					if !boundProgram(it, a.Argv[0]) {
						d.kuraEvent(it.Name, "run", a.Argv[0], "demo", "deny", "denied")
						err = denied("The use of %s was denied.", it.Name)
						return
					}
					it.Uses++
					it.LastUsed = ms(d.now())
					d.kuraEvent(it.Name, "run", a.Argv[0], "demo", "allow", "exit 0")
				}
				d.record(wire.Entry{Kind: "use", Title: "Ran " + filepath.Base(a.Argv[0]), Detail: strings.Join(a.Argv, " "), Outcome: "ok", DurationMs: 380})
			}
		})
		if err != nil {
			return nil, err
		}
		_ = c.conn.WriteChunk(wire.FrameOutput, []byte("the Oni demo ran "+strings.Join(a.Argv, " ")+"\n"))
		return wire.UseRunResult{Exit: 0}, nil
	})

	quick(wire.OpUseFill, func(c *call) (any, error) {
		a, err := args[wire.UseFillArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if !d.kura.exists || d.kura.locked {
			return nil, wire.NewError(wire.CodeLocked, "Kura is locked.")
		}
		it := d.kura.item(a.Login)
		if it == nil || it.Kind != "login" {
			return nil, notFound("Kura holds no login with that label.")
		}
		if !oneOf(a.Field, wire.FieldUsername, wire.FieldPassword, wire.FieldCode, wire.FieldBoth) {
			return nil, invalid("A fill types the username, the password, a code or both.")
		}
		if a.Field == wire.FieldCode && !it.HasCode {
			return nil, invalid("%s has no one-time code.", it.Name)
		}
		it.Uses++
		it.LastUsed = ms(d.now())
		d.kuraEvent(it.Name, "fill", "firefox", "demo", "once", "ok")
		d.record(wire.Entry{Kind: "use", Title: "Typed " + it.Name, Detail: a.Field, Outcome: "ok", DurationMs: 640})
		return nil, nil
	})
}

// putItem adds or changes an item under the store's rules and returns it.
// Nothing is changed when it refuses.
func (d *Daemon) putItem(in wire.ItemInput) (*secret, error) {
	k := &d.kura
	if !oneOf(in.Kind, "variable", "key", "login") {
		return nil, invalid("%q is not a kind of item: use variable, key or login.", in.Kind)
	}
	name := strings.TrimSpace(in.Name)
	if name != "" {
		if in.Kind == "login" {
			if !oneLine(name, 100) {
				return nil, invalid("A login's label must be one line of 1 to 100 characters without spaces at its ends.")
			}
		} else if err := checkItemName(name); err != nil {
			return nil, err
		}
	}
	set := in.Set
	if set != "" {
		if in.Kind != "variable" {
			return nil, invalid("Only a variable belongs to a set.")
		}
		set, _ = k.setName(set)
		if err := checkSetName(set); err != nil {
			return nil, err
		}
	}
	if in.Provider != "" {
		if in.Kind != "key" {
			return nil, invalid("Only a key names a provider.")
		}
		if !kuraSlugRE.MatchString(in.Provider) {
			return nil, invalid("%q is not a valid provider id.", in.Provider)
		}
	}
	note := strings.TrimSpace(in.Note)
	if !oneLine(note, 200) {
		return nil, invalid("A note must be one line of at most 200 characters.")
	}
	next := secret{}
	if in.ID == "" {
		if name == "" {
			return nil, invalid("A new item needs a name.")
		}
		next.Item = wire.Item{ID: d.id("item"), Kind: in.Kind, Created: ms(d.now()), Bindings: []wire.Binding{}}
	} else {
		old := k.byID(in.ID)
		if old == nil {
			return nil, notFound("Kura holds no such item.")
		}
		if old.Kind != in.Kind {
			return nil, invalid("An item's kind cannot change.")
		}
		next = *old
	}
	if name != "" {
		next.Name = name
	}
	next.Set, next.Provider, next.Note = set, in.Provider, note
	if in.Kind == "login" {
		if in.Value != nil {
			return nil, invalid("A login has a user name and a password, not a value.")
		}
		if in.Username != nil {
			username := strings.TrimSpace(*in.Username)
			if !oneLine(username, 256) {
				return nil, invalid("A user name must be one line of at most 256 characters.")
			}
			next.Username = username
		}
		if in.Password != nil {
			password := strings.TrimRight(*in.Password, "\r\n")
			if err := secretText(password, "password"); err != nil {
				return nil, err
			}
			next.password, next.Size = password, len(password)
		}
		if in.CodeSeed != nil {
			next.seed = ""
			if strings.TrimSpace(*in.CodeSeed) != "" {
				seed, err := seedText(*in.CodeSeed)
				if err != nil {
					return nil, err
				}
				next.seed = seed
			}
			next.HasCode = next.seed != ""
		}
		if next.password == "" {
			return nil, invalid("A login needs a password.")
		}
	} else {
		if in.Username != nil && *in.Username != "" || in.Password != nil || in.CodeSeed != nil {
			return nil, invalid("Only a login has a user name, a password or a one-time code.")
		}
		switch {
		case in.Value != nil && in.Kind == "key":
			value := strings.TrimRight(*in.Value, "\r\n")
			if err := secretText(value, "key"); err != nil {
				return nil, err
			}
			next.value, next.Size = value, len(value)
		case in.Value != nil:
			if len(*in.Value) > maxValue {
				return nil, invalid("A value may be at most 64 KiB.")
			}
			if strings.ContainsRune(*in.Value, 0) {
				return nil, invalid("A variable's value cannot hold a NUL byte.")
			}
			next.value, next.Size = *in.Value, len(*in.Value)
		case in.ID == "":
			return nil, invalid("A new %s needs a value.", in.Kind)
		}
	}
	if in.Bindings != nil {
		bindings, err := d.checkBindings(in.Kind, in.Bindings)
		if err != nil {
			return nil, err
		}
		next.Bindings = bindings
	}
	if next.Set != "" && d.set(next.Set) == nil {
		return nil, notFound("There is no set named %s.", next.Set)
	}
	next.Updated = ms(d.now())
	saved := &next
	i := slices.IndexFunc(k.items, func(it *secret) bool { return it.ID == next.ID })
	if i >= 0 {
		// uniqueness is judged with the old record out of the way
		old := k.items[i]
		k.items[i] = saved
		if err := k.unique(saved); err != nil {
			k.items[i] = old
			return nil, err
		}
		return saved, nil
	}
	if err := k.unique(saved); err != nil {
		return nil, err
	}
	k.items = append(k.items, saved)
	return saved, nil
}

func boundHost(it *secret, host string) bool {
	for _, b := range it.Bindings {
		if b.Kind != "host" {
			continue
		}
		if b.Host == host || strings.HasPrefix(b.Host, "*.") && strings.HasSuffix(host, b.Host[1:]) {
			return true
		}
	}
	return false
}

func boundProgram(it *secret, program string) bool {
	for _, b := range it.Bindings {
		if b.Kind == "program" && (b.Program == program || filepath.Base(b.Program) == program) {
			return true
		}
	}
	return false
}
