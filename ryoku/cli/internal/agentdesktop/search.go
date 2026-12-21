package agentdesktop

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"

	wm "ryoku-wm"
)

func searchWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

func searchScore(words []string, text string) int {
	have := searchWords(text)
	score := 0
	seen := make(map[string]bool, len(words))
	for _, word := range words {
		if !seen[word] && slices.Contains(have, word) {
			score++
		}
		seen[word] = true
	}
	return score
}

func intentWords(text string) []string {
	return slices.DeleteFunc(searchWords(text), func(word string) bool {
		return slices.Contains([]string{"a", "an", "and", "any", "for", "in", "it", "my", "of", "on", "or", "the", "to", "with"}, word)
	})
}

func rankMatches[T any](items []T, score func(T) int, limit int) []T {
	type match struct {
		item  T
		score int
	}
	ranked := make([]match, 0, len(items))
	for _, item := range items {
		if points := score(item); points > 0 {
			ranked = append(ranked, match{item, points})
		}
	}
	slices.SortStableFunc(ranked, func(a, b match) int { return cmp.Compare(b.score, a.score) })
	result := make([]T, 0, min(limit, len(ranked)))
	for _, hit := range ranked[:min(limit, len(ranked))] {
		result = append(result, hit.item)
	}
	return result
}

var operationSynonyms = map[string]string{
	"appearance.scheme": "dark light theme colours colors",
	"audio.volume":      "volume sound quieter louder",
	"system.status":     "update updates",
	"manager.storage":   "disk space storage",
}

func matchesAppName(words []string, apps []desktopApp) bool {
	if len(words) == 0 {
		return false
	}
	name := strings.Join(words, " ")
	target := name
	if len(words) > 1 && slices.Contains([]string{"open", "launch", "start"}, words[0]) {
		target = strings.Join(words[1:], " ")
	}
	return slices.ContainsFunc(apps, func(app desktopApp) bool {
		label := strings.Join(intentWords(app.Name), " ")
		id := strings.Join(searchWords(strings.TrimSuffix(app.ID, ".desktop")), " ")
		return label == name || label == target || id == name || id == target
	})
}

// IsComputerUse reports whether an operation uses screen or input controls.
// Switching keyboard layouts is a normal desktop operation.
func IsComputerUse(id string) bool {
	switch id {
	case "keyboard.key", "keyboard.type", "terminal.type":
		return true
	}
	return strings.HasPrefix(id, "screen.") || strings.HasPrefix(id, "pointer.") || strings.HasPrefix(id, "ui.")
}

func searchOperations(operations []operation, query string, words []string, apps []desktopApp) []operation {
	queryWords := searchWords(query)
	start := strings.Join(queryWords[:min(2, len(queryWords))], " ")
	question := strings.HasSuffix(query, "?") || slices.Contains([]string{"how much", "what is", "is there"}, start)
	launch := matchesAppName(words, apps)
	audioIntent := searchScore(words, operationSynonyms["audio.volume"]) > 0
	// An exact ID or app name beats word overlap within its group.
	// Keep app integrations such as terminal typing eligible for the shortlist.
	priority := 3*len(words) + 2
	matches := rankMatches(operations, func(op operation) int {
		if op.ID == "ui.locate" && question {
			return 0
		}
		if op.ID == "system.shutdown" && audioIntent && searchScore(words, "shut shutdown poweroff") == 0 {
			return 0
		}
		score := searchScore(words, op.ID+" "+op.Label+" "+op.program+" "+op.Hint)
		if aliases := operationSynonyms[op.ID]; aliases != "" {
			score += 2 * searchScore(words, aliases)
		}
		if op.ID == "app.launch" && launch {
			score = priority - 1
		}
		if strings.EqualFold(query, op.ID) {
			score = priority
		}
		if score > 0 && (op.Source == "desktop" || !IsComputerUse(op.ID)) {
			score += priority
		}
		return score
	}, 8)
	return rankMatches(matches, func(op operation) int {
		if IsComputerUse(op.ID) {
			return 1
		}
		return 2
	}, len(matches))
}

func searchDesktop(ctx context.Context, encoder *json.Encoder, client *wm.Client, args []string) error {
	query := strings.TrimSpace(strings.Join(args, " "))
	if query == "" || len(query) > 240 {
		return errors.New("enter a command or app search under 240 characters")
	}
	words := intentWords(query)
	apps, _ := desktopApps()
	book, _ := installedReference()
	live, err := liveManifest(ctx, client)
	if err != nil {
		return err
	}
	return encoder.Encode(struct {
		Operations []operation        `json:"operations"`
		Apps       []desktopApp       `json:"apps"`
		Reference  []referenceCommand `json:"reference"`
	}{
		Operations: searchOperations(live.Operations, query, words, apps),
		Apps: rankMatches(apps, func(app desktopApp) int {
			return searchScore(words, app.Name+" "+strings.TrimSuffix(app.ID, ".desktop"))
		}, 5),
		Reference: rankMatches(book.Commands, func(row referenceCommand) int {
			return 3*searchScore(words, row.Title+" "+row.Command) + searchScore(words, row.Description)
		}, 8),
	})
}
