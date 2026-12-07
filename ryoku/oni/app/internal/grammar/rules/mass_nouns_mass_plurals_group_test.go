package rules

import (
	"ryoku/oni/app/internal/grammar/dict"
	"ryoku/oni/app/internal/grammar/linttest"
	"testing"
)

func TestMassNounsMassPlurals_FixKindOfAdvices(t *testing.T) {
	linttest.AssertSuggestionResult(t, "IMO these kind of advices never matters.", NewCurated(dict.Curated(), dict.American), "IMO these kind of advice never matters.")
}
