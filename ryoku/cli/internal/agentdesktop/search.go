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
		Operations: rankMatches(live.Operations, func(op operation) int {
			score := searchScore(words, op.ID+" "+op.Label+" "+op.program+" "+op.Hint)
			if score > 0 && strings.EqualFold(query, op.ID) {
				score += 20
			}
			return score
		}, 8),
		Apps: rankMatches(apps, func(app desktopApp) int {
			return searchScore(words, app.Name+" "+strings.TrimSuffix(app.ID, ".desktop"))
		}, 5),
		Reference: rankMatches(book.Commands, func(row referenceCommand) int {
			return 3*searchScore(words, row.Title+" "+row.Command) + searchScore(words, row.Description)
		}, 8),
	})
}
