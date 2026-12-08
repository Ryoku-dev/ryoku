package catalog

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Parameter counts that bound the classes: a model up to LightParams is
// light, one up to StandardParams standard, a larger one strong.
const (
	LightParams    int64 = 4_500_000_000
	StandardParams int64 = 14_000_000_000
)

// What decided a model's class.
const (
	ClassBySetting = "setting"
	ClassBySize    = "size"
	ClassByListing = "listing"
	ClassByName    = "name"
	ClassByDefault = "default"
)

// smallWindow is a context window so small that the model can only be one
// for light work.
const smallWindow = 8192

// Words in a model id that say its class. A light word wins over a strong
// one: o4-mini is the small o4.
var (
	lightWords  = []string{"mini", "nano", "lite", "haiku", "small", "tiny", "micro", "instant", "flash"}
	strongWords = []string{"opus", "pro", "max", "ultra", "sol", "large", "thinking", "reasoner", "r1", "o1", "o3"}
)

// sizeInID is a parameter count written in a model id: 7b, 1.5B, 270m.
// The letter before the digits must not be one, so gemma's e2b (an
// effective size) and a version such as v3 are not read.
var sizeInID = regexp.MustCompile(`(?i)(?:^|[^a-z0-9.])([0-9]+(?:\.[0-9]+)?)([bm])(?:$|[^a-z0-9])`)

// ClassOf resolves the class of m, and what decided it, in this order: the
// person's setting, the parameter count (the server's, or the one written
// in the id), what the listing says (a reasoning model is strong, one with
// a window of 8,192 tokens or less light), the words of the id, and
// standard when nothing says.
func ClassOf(m *Model, setting string) (class, by string) {
	if slices.Contains(Classes, setting) {
		return setting, ClassBySetting
	}
	params := m.Params
	if params <= 0 {
		params = ParamsInID(m.ID)
	}
	if params > 0 {
		return classOfParams(params), ClassBySize
	}
	switch {
	case m.Reasoning:
		return ClassStrong, ClassByListing
	case m.Context > 0 && m.Context <= smallWindow:
		return ClassLight, ClassByListing
	}
	if class := classOfWords(m.ID); class != "" {
		return class, ClassByName
	}
	return ClassStandard, ClassByDefault
}

func classOfParams(n int64) string {
	switch {
	case n <= LightParams:
		return ClassLight
	case n <= StandardParams:
		return ClassStandard
	}
	return ClassStrong
}

// ClassOfName is the class the words of a model name say, empty when they
// say none. A harness's own model names (claude-haiku-4-5, gpt-5-mini) are
// read the same way.
func ClassOfName(name string) string {
	return classOfWords(name)
}

func classOfWords(id string) string {
	tokens := strings.FieldsFunc(strings.ToLower(id), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	strong := false
	for _, token := range tokens {
		if slices.Contains(lightWords, token) {
			return ClassLight
		}
		strong = strong || slices.Contains(strongWords, token)
	}
	if strong {
		return ClassStrong
	}
	return ""
}

// ParamsInID is the parameter count a model id names, 0 when none. A
// mixture of experts such as 30b-a3b is read by its first, total, count.
func ParamsInID(id string) int64 {
	m := sizeInID.FindStringSubmatch(id)
	if m == nil {
		return 0
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil || n <= 0 {
		return 0
	}
	scale := 1e9
	if strings.EqualFold(m[2], "m") {
		scale = 1e6
	}
	return int64(n * scale)
}

// Settle is p with its models settled: a model the person's settings name
// that p does not serve yet is added (for a provider the person added), and
// every model gets its class, whether it reads pictures and, where the
// person chose, its tool support.
// The models are a new slice; p's own are not changed.
func Settle(p Provider) Provider {
	models := make([]Model, 0, len(p.Models)+len(p.Settings))
	models = append(models, p.Models...)
	if p.Custom {
		ids := make([]string, 0, len(p.Settings))
		for id := range p.Settings {
			if !slices.ContainsFunc(models, func(m Model) bool { return m.ID == id }) {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		for _, id := range ids {
			models = append(models, Model{ID: id, Name: id, Named: true, ToolsUnknown: true})
		}
	}
	for i := range models {
		m := &models[i]
		s := p.Settings[m.ID]
		m.Class, m.ClassBy = ClassOf(m, s.Class)
		switch s.Tools {
		case ToolsYes:
			m.Tools, m.ToolsUnknown, m.ToolsBy = true, false, ToolsBySetting
		case ToolsNo:
			m.Tools, m.ToolsUnknown, m.ToolsBy = false, false, ToolsBySetting
		}
		settleVision(m, s.Vision)
	}
	p.Models = models
	return p
}
