package harness

import (
	"context"

	"ryoku/oni/wire"
)

// genericDriver is any harness Oni has no built-in knowledge of. Everything
// comes from its record: the run recipe, the model template and the model
// command. Its config format is unknown, so it is never wired durably; a
// session reaches the Gate through the usual provider variables.
type genericDriver struct{}

func (genericDriver) Name() string                { return DriverGeneric }
func (genericDriver) Detect(rec Record) Detection { return detect(rec) }

func (genericDriver) Files(rec Record, home string) []ManagedFile { return skillAndHook(rec, home) }

func (genericDriver) Ready(Record, string) (bool, string) { return true, "" }

func (genericDriver) RunArgs(rec Record, sel Selection) ([]string, error) {
	return baseRunArgs(rec, sel)
}

func (genericDriver) Answer(out []byte) (string, error) { return answerRaw(out) }

func (genericDriver) Models(ctx context.Context, rec Record) (ModelList, error) {
	if rec.ACP {
		return acpModels(ctx, rec)
	}
	return commandModels(ctx, rec)
}

func (genericDriver) StateDirs(rec Record, home string) []string { return stateDirs(rec, home) }

func (genericDriver) SessionEnv(_ Record, g Endpoint) []string {
	base := gateBase(g)
	return []string{
		"OPENAI_BASE_URL=" + base + "/v1",
		"OPENAI_API_KEY=" + g.Token,
		"ANTHROPIC_BASE_URL=" + base,
		"ANTHROPIC_AUTH_TOKEN=" + g.Token,
	}
}

func (genericDriver) SessionArgs(Record, Endpoint) []string { return nil }

func (genericDriver) Wire(Record, string, Endpoint) ([]Change, error) { return nil, nil }
func (genericDriver) Unwire(Record, string) ([]Change, error)         { return nil, nil }
func (genericDriver) WireState(Record, string) string                 { return wire.WireUnsupported }
