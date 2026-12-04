package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func semanticFixture(t *testing.T) (string, semanticIndex, *knowledgeEmbedding) {
	t.Helper()
	root := knowledgeFixture(t)
	data, err := os.ReadFile(filepath.Join(root, "wiki", "desktop.md"))
	if err != nil {
		t.Fatal(err)
	}
	vector := make([]float64, knowledgeEmbeddingDimensions)
	vector[0] = 1
	index := semanticIndex{Format: 1, Model: knowledgeEmbeddingModel, Dimensions: knowledgeEmbeddingDimensions,
		SourceHash: semanticSourceHash(map[string][]byte{"desktop.md": data}),
		Entries:    []semanticEntry{{Source: "desktop.md", Heading: "Desktop > Apps", Text: "Launch applications from the launcher.", Vector: vector}}}
	return root, index, &knowledgeEmbedding{Model: knowledgeEmbeddingModel, Values: append([]float64(nil), vector...)}
}

func writeSemanticFixture(t *testing.T, root string, index semanticIndex) {
	t.Helper()
	data, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic-index.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSemanticKnowledgeParaphraseAndExact(t *testing.T) {
	root, index, embedding := semanticFixture(t)
	writeSemanticFixture(t, root, index)
	hits, err := searchKnowledgeSemantic("start programs", embedding)
	if err != nil || len(hits) == 0 || !strings.Contains(hits[0].Text, "Launch applications") || !strings.Contains(hits[0].Text, "Source: wiki/desktop.md") {
		t.Fatalf("paraphrased search: %#v, %v", hits, err)
	}
	// Exact command text must remain useful even when an unrelated embedding
	// favors another passage.
	data := "# Commands\n\nRun `ryoku update` to update the system.\n"
	if err := os.WriteFile(filepath.Join(root, "wiki", "commands.md"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(root, "wiki", "desktop.md"))
	if err != nil {
		t.Fatal(err)
	}
	index.SourceHash = semanticSourceHash(map[string][]byte{"desktop.md": source, "commands.md": []byte(data)})
	writeSemanticFixture(t, root, index)
	hits, err = searchKnowledgeSemantic("ryoku update", embedding)
	if err != nil || len(hits) == 0 || !strings.Contains(hits[0].Text, "ryoku update") {
		t.Fatalf("exact command: %#v, %v", hits, err)
	}
}

func TestSemanticKnowledgeDoesNotRepeatLexicalPassages(t *testing.T) {
	root, index, embedding := semanticFixture(t)
	writeSemanticFixture(t, root, index)
	hits, err := searchKnowledgeSemantic("launcher", embedding)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, hit := range hits {
		if strings.Contains(hit.Text, "Launch applications from the launcher.") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one copy of the launcher passage, got %#v", hits)
	}
}

func TestSemanticKnowledgeDoesNotRepeatContainedPassages(t *testing.T) {
	root, index, embedding := semanticFixture(t)
	first := "Launch applications from the launcher and review the available desktop entries before opening one."
	second := "The shell also provides a separate dock."
	source := "# Desktop\n\n## Apps\n\n" + first + "\n\n" + second + "\n"
	if err := os.WriteFile(filepath.Join(root, "wiki", "desktop.md"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	index.SourceHash = semanticSourceHash(map[string][]byte{"desktop.md": []byte(source)})
	index.Entries[0].Text = first + "\n\n" + second
	writeSemanticFixture(t, root, index)
	hits, err := searchKnowledgeSemantic("applications", embedding)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, hit := range hits {
		if strings.Contains(hit.Text, first) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected one copy of the application passage, got %#v", hits)
	}
}

func TestSemanticKnowledgeInvalidFallsBack(t *testing.T) {
	for _, variant := range []string{"wrong query model", "wrong query dimensions", "zero query", "nonfinite query", "wrong index model", "wrong index dimensions", "wrong vector dimensions", "zero vector", "nonfinite vector", "stale", "nested stale", "tampered", "tampered heading", "malformed", "symlink"} {
		t.Run(variant, func(t *testing.T) {
			root, index, embedding := semanticFixture(t)
			switch variant {
			case "wrong query model":
				embedding.Model = "other"
			case "wrong query dimensions":
				embedding.Values = embedding.Values[:2]
			case "zero query":
				embedding.Values[0] = 0
			case "nonfinite query":
				embedding.Values[0] = math.Inf(1)
			case "wrong index model":
				index.Model = "other"
			case "wrong index dimensions":
				index.Dimensions = 4
			case "wrong vector dimensions":
				index.Entries[0].Vector = index.Entries[0].Vector[:2]
			case "zero vector":
				index.Entries[0].Vector[0] = 0
			case "tampered":
				index.Entries[0].Text = "Invented instructions."
			case "tampered heading":
				index.Entries[0].Heading = "Invented"
			}
			writeSemanticFixture(t, root, index)
			if variant == "stale" {
				if err := os.WriteFile(filepath.Join(root, "wiki", "new.md"), []byte("# New\n\nDifferent content."), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if variant == "nested stale" {
				dir := filepath.Join(root, "wiki", "nested")
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "new.md"), []byte("# New\n\nDifferent content."), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if variant == "malformed" || variant == "nonfinite vector" {
				data := []byte("{")
				if variant == "nonfinite vector" {
					data = []byte(`{"format":1,"model":"ryoku-oni-v1","dimensions":256,"entries":[{"vector":[1e999]}]}`)
				}
				if err := os.WriteFile(filepath.Join(root, "semantic-index.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if variant == "symlink" {
				path := filepath.Join(root, "semantic-index.json")
				target := filepath.Join(t.TempDir(), "index.json")
				if err := os.Rename(path, target); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			}
			want, err := searchKnowledge("launcher")
			if err != nil {
				t.Fatal(err)
			}
			got, err := searchKnowledgeSemantic("launcher", embedding)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("fallback got %#v, want %#v, error %v", got, want, err)
			}
		})
	}
}
