package demo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"ryoku-i18n"

	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

const (
	demoLocalID = "rashin-models/lfm3-omni-2b"
	demoFreeID  = "openrouter/qwen/qwen3-coder:free"
	demoPaidID  = "anthropic/claude-sonnet-5-5"

	// RASHIN_DEMO_LOCAL_HARDWARE names the computer the demo pretends to be: unset is the hybrid laptop,
	// igpu, cpu, big and arc are the others
	demoHardwareEnv = "RASHIN_DEMO_LOCAL_HARDWARE"

	// RASHIN_DEMO_LOCAL_STATES=1 installs a model for every way a plan can turn out
	demoStatesEnv = "RASHIN_DEMO_LOCAL_STATES"

	demoPartialID  = "qwen3-coder-14b"
	demoRetryID    = "qwq-32b"
	demoImportedID = "local-7c1d0f52a9b3e604"
	demoBrokenID   = "local-19e4b07cd2a85f36"
)

// the computer the demo pretends to be: what llama.cpp would list and the memory beside it
type demoMachine struct {
	devices []protocol.LocalDevice
	ramMiB  int
}

func demoMachineNow() demoMachine {
	radeon := protocol.LocalDevice{ID: "Vulkan0", Name: "AMD Radeon 780M", TotalMiB: 15700, FreeMiB: 9800, Kind: protocol.LocalDeviceIntegrated}
	switch os.Getenv(demoHardwareEnv) {
	case "igpu":
		return demoMachine{devices: []protocol.LocalDevice{radeon}, ramMiB: 15700}
	case "cpu":
		return demoMachine{ramMiB: 7800}
	case "big":
		return demoMachine{ramMiB: 64000, devices: []protocol.LocalDevice{
			{ID: "Vulkan0", Name: "NVIDIA GeForce RTX 4090", TotalMiB: 24564, FreeMiB: 23100, Kind: protocol.LocalDeviceDiscrete},
		}}
	case "arc":
		return demoMachine{ramMiB: 31800, devices: []protocol.LocalDevice{
			{ID: "Vulkan0", Name: "Intel Arc A770", TotalMiB: 16288, FreeMiB: 15200, Kind: protocol.LocalDeviceDiscrete},
		}}
	}
	radeon.ID = "Vulkan1"
	return demoMachine{ramMiB: 31800, devices: []protocol.LocalDevice{
		{ID: "Vulkan0", Name: "NVIDIA GeForce RTX 4070", TotalMiB: 8188, FreeMiB: 6100, Kind: protocol.LocalDeviceDiscrete},
		radeon,
	}}
}

// demoPlan stands in for the daemon's planner and keeps its order of preference: a card that holds the
// whole model, shared graphics memory that leaves the system room, part of the model on a card, then
// the processor. device is the setting for every model, override the one for this model.
func demoPlan(machine demoMachine, bytes, params int64, trained int, device string, override protocol.LocalModelOverride) protocol.LocalPlan {
	layers := 24
	switch {
	case params >= 30_000_000_000:
		layers = 64
	case params >= 12_000_000_000:
		layers = 40
	case params >= 5_000_000_000:
		layers = 32
	}
	weights := max(int(bytes>>20), 1)
	// MiB of full precision cache per 1024 tokens
	perK := layers * 4
	cache := func(tokens int, kind string) int {
		size := perK * tokens / 1024
		if kind == protocol.LocalKVQ8 {
			size = (size*34 + 63) / 64
		}
		return size
	}
	if trained <= 0 {
		trained = protocol.LocalMinContext
	}
	floor := min(protocol.LocalMinContext, trained)
	want := override.Device
	if want == "" {
		want = device
	}
	system := max(machine.ramMiB-max(4096, machine.ramMiB/4), 0)
	room := func(d protocol.LocalDevice) int {
		free := d.FreeMiB - max(768, d.FreeMiB/10)
		if d.Kind == protocol.LocalDeviceIntegrated {
			free = min(free, system)
		}
		return max(free, 0)
	}
	allowed := func(d protocol.LocalDevice) bool {
		return want != protocol.BackendCPU && (want == "" || want == d.ID)
	}
	need := weights + cache(floor, protocol.LocalKVF16) + 256
	plan := protocol.LocalPlan{Device: protocol.BackendCPU, Kind: protocol.LocalDeviceCPU, Layers: layers, KVType: protocol.LocalKVF16}
	budget := system
	for _, kind := range []string{protocol.LocalDeviceDiscrete, protocol.LocalDeviceIntegrated} {
		for _, d := range machine.devices {
			if d.Kind != kind || !allowed(d) || room(d) < need {
				continue
			}
			if plan.Kind == protocol.LocalDeviceCPU || room(d) > budget {
				plan.Device, plan.DeviceName, plan.Kind, plan.GPULayers, budget = d.ID, d.Name, kind, layers, room(d)
			}
		}
		if plan.Kind != protocol.LocalDeviceCPU {
			break
		}
	}
	if plan.Kind == protocol.LocalDeviceCPU && system >= need {
		for _, d := range machine.devices {
			spare := room(d) - cache(floor, protocol.LocalKVF16) - 256
			if d.Kind != protocol.LocalDeviceDiscrete || !allowed(d) || spare < 1024 {
				continue
			}
			plan.Device, plan.DeviceName, plan.Kind = d.ID, d.Name, protocol.LocalDeviceDiscrete
			plan.GPULayers = max(1, min(layers-1, layers*spare/weights))
			break
		}
	}
	if override.KVType != "" {
		plan.KVType = override.KVType
	}
	spare := budget - weights - 256
	sizes := []int{8192, 16384, 32768, 65536}
	if trained < protocol.LocalMinContext {
		sizes = []int{trained}
	}
	for _, tokens := range sizes {
		if tokens <= trained && cache(tokens, plan.KVType) <= spare {
			plan.ContextOptions = append(plan.ContextOptions, tokens)
			plan.Context = tokens
		}
	}
	compact := false
	if override.KVType == "" {
		for _, tokens := range sizes {
			if tokens <= trained && tokens > plan.Context && cache(tokens, protocol.LocalKVQ8) <= spare {
				plan.KVType, plan.Context, compact = protocol.LocalKVQ8, tokens, true
				plan.ContextOptions = append(plan.ContextOptions, tokens)
				break
			}
		}
	}
	if override.Context > 0 && slices.Contains(plan.ContextOptions, override.Context) {
		plan.Context = override.Context
	}
	switch {
	case plan.Context == 0:
		plan.Verdict, plan.Context, plan.GPULayers = protocol.LocalVerdictTooBig, floor, 0
		plan.Reason = i18n.T("There is not enough free memory for this model and a usable context.")
	case plan.Kind == protocol.LocalDeviceCPU:
		plan.Verdict = protocol.LocalVerdictCPU
		switch {
		case want == protocol.BackendCPU:
			plan.Reason = i18n.T("Set to run on the processor.")
		case len(machine.devices) == 0:
			plan.Reason = i18n.T("This computer has no graphics card llama.cpp can use, so the processor runs it.")
		default:
			plan.Reason = i18n.T("No graphics card has enough free memory, so the processor runs it.")
		}
	case plan.GPULayers < layers:
		plan.Verdict = protocol.LocalVerdictSplit
		plan.Reason = i18n.T("The graphics card holds part of the model and its context; the remaining layers run from system memory, which is slower.")
	case plan.Kind == protocol.LocalDeviceIntegrated:
		plan.Verdict = protocol.LocalVerdictShared
		plan.Reason = i18n.T("Shared graphics memory holds the model and leaves the system enough.")
	default:
		plan.Verdict = protocol.LocalVerdictCard
		plan.Reason = i18n.T("The graphics card holds the whole model and its context.")
	}
	if plan.Verdict != protocol.LocalVerdictTooBig && (trained < protocol.LocalMinContext || params < 500_000_000) {
		plan.Verdict = protocol.LocalVerdictUnsuitable
		plan.Reason = i18n.T("This model has too little capacity or context for Rashin's everyday tasks; plain chat is still possible.")
	}
	if plan.Verdict != protocol.LocalVerdictTooBig {
		if compact {
			plan.Reason += " " + i18n.T("An 8-bit cache makes the longer context fit.")
		}
		if override != (protocol.LocalModelOverride{}) {
			plan.Reason = i18n.T("Using your settings within the memory that is free.")
		}
	}
	plan.EstimatedMiB = weights + cache(plan.Context, plan.KVType) + 256
	return plan
}

func demoModelBytes(model protocol.LocalModel) (total int64) {
	for _, file := range model.Files {
		total += file.Size
	}
	return total
}

// every installed model gets a fresh plan; one in memory keeps the plan it was loaded with beside it
func demoPlanLocal(local *protocol.LocalResult, settings protocol.LocalModelsSettings) {
	machine := demoMachineNow()
	loaded := make(map[string]protocol.LocalPlan, len(local.Runtime.Loaded))
	for index := range local.Models {
		model := &local.Models[index]
		if model.State != protocol.LocalInstalled {
			model.Plan = protocol.LocalPlan{}
			continue
		}
		model.Plan = demoPlan(machine, demoModelBytes(*model), model.Params, model.Context, settings.Device, settings.Overrides[model.ID])
		if !slices.Contains(local.Runtime.Loaded, model.ID) {
			continue
		}
		running, kept := local.Runtime.Plans[model.ID]
		if !kept {
			running = model.Plan
			running.ActualContext = running.Context
			if model.ID == demoRetryID && running.Context > protocol.LocalMinContext {
				// the one fixture whose first load fails, so the retry line has something to say
				running.ActualContext = running.Context / 2
				running.Retry = i18n.Tf("The first load ran out of memory at %dK context, so Rashin loaded it again at %dK.",
					running.Context/1000, running.ActualContext/1000)
			}
		}
		loaded[model.ID] = running
	}
	local.Runtime.Plans = nil
	if len(loaded) > 0 {
		local.Runtime.Plans = loaded
	}
}

func demoLocalResult() protocol.LocalResult {
	installed := protocol.LocalModel{
		ID: "lfm3-omni-2b", Name: "LFM3 Omni 2B", Repo: "LiquidAI/LFM3-Omni-2B-GGUF",
		Revision: "d508b88f08a5b4286f2d2805a6a8d69a0ff44c72", Class: protocol.LocalClassLight,
		Params: 2_000_000_000, Context: 32768, Tools: true, Vision: true, Audio: true,
		Catalogue: true, State: protocol.LocalInstalled,
		Files: []protocol.LocalFile{
			{Name: "LFM3-Omni-2B-Q4_K_M.gguf", Role: protocol.LocalFileModel, Size: 1_100_000_000, Done: 1_100_000_000, Quant: "Q4_K_M"},
			{Name: "mmproj-LFM3-Omni-2B.gguf", Role: protocol.LocalFileMmproj, Size: 292_000_000, Done: 292_000_000},
		},
		License: protocol.LocalLicense{Name: "LFM Open License v1.0", URL: "https://www.liquid.ai/lfm-license", Note: i18n.T("Commercial use only below US$10M annual revenue.")},
	}
	available := protocol.LocalModel{
		ID: "qwen3-coder-7b", Name: "Qwen3 Coder 7B", Repo: "Qwen/Qwen3-Coder-7B-GGUF", Revision: "demo-qwen-revision",
		Class: protocol.LocalClassMain, Params: 7_000_000_000, Context: 131072, Tools: true, Catalogue: true,
		State: protocol.LocalAvailable, Files: []protocol.LocalFile{{Name: "Qwen3-Coder-7B-Q4_K_M.gguf", Role: protocol.LocalFileModel, Size: 4_700_000_000, Quant: "Q4_K_M"}},
		License: protocol.LocalLicense{Name: "Apache 2.0", URL: "https://www.apache.org/licenses/LICENSE-2.0"},
	}
	partial := protocol.LocalModel{
		ID: "gemma-3-4b-it", Name: "Gemma 3 4B", Repo: "ggml-org/gemma-3-4b-it-GGUF", Revision: "demo-gemma-revision",
		Class: protocol.LocalClassLight, Params: 4_000_000_000, Context: 32768, Tools: true, Vision: true,
		State: protocol.LocalPaused, Files: []protocol.LocalFile{{Name: "gemma-3-4b-it-Q4_K_M.gguf", Role: protocol.LocalFileModel, Size: 2_700_000_000, Done: 1_080_000_000, Quant: "Q4_K_M"}},
		License: protocol.LocalLicense{Name: "Gemma Terms of Use", URL: "https://ai.google.dev/gemma/terms"},
	}
	machine := demoMachineNow()
	result := protocol.LocalResult{
		Models: []protocol.LocalModel{installed, available, partial},
		Runtime: protocol.LocalRuntime{
			State: protocol.RuntimeStopped, Source: protocol.RuntimeManaged,
			Path:  filepath.Join(paths.LlamaRuntimeDir(), "llama-b12521", "llama-server"),
			Build: 12521, MinBuild: 11960, Version: "b12521", Backend: protocol.BackendVulkan,
			Devices: machine.devices,
			Offer:   []string{protocol.BackendVulkan, protocol.BackendCPU},
		},
	}
	if len(machine.devices) == 0 {
		result.Runtime.Backend = protocol.BackendCPU
	}
	if os.Getenv(demoStatesEnv) == "1" {
		result.Models = append(result.Models, demoLocalStates()...)
	}
	for _, model := range result.Models {
		for _, file := range model.Files {
			result.DiskBytes += file.Done
		}
	}
	if os.Getenv("RASHIN_DEMO_LOCAL_RUNNING") == "1" {
		result.Runtime.State, result.Runtime.Address = protocol.RuntimeReady, "http://127.0.0.1:41873/v1"
		result.Runtime.Loaded, result.Runtime.ActiveModel = []string{"lfm3-omni-2b"}, "lfm3-omni-2b"
	}
	demoPlanLocal(&result, protocol.LocalModelsSettings{})
	if plan, running := result.Runtime.Plans["lfm3-omni-2b"]; running {
		result.Runtime.LoadedMiB = plan.EstimatedMiB
	}
	return result
}

// installed models the stock list has no room for: one too large for most cards, one whose first load
// fails, one that came from a file and cannot answer, and one from a file whose copy went bad
func demoLocalStates() []protocol.LocalModel {
	whole := func(name, quant string, size int64) []protocol.LocalFile {
		return []protocol.LocalFile{{Name: name, Role: protocol.LocalFileModel, Size: size, Done: size, Quant: quant}}
	}
	return []protocol.LocalModel{
		{
			ID: demoPartialID, Name: "Qwen3 Coder 14B", Repo: "Qwen/Qwen3-Coder-14B-GGUF", Revision: "demo-qwen-14b-revision",
			Class: protocol.LocalClassMain, Params: 14_000_000_000, Context: 131072, Tools: true, Reasoning: true,
			State: protocol.LocalInstalled, Files: whole("Qwen3-Coder-14B-Q4_K_M.gguf", "Q4_K_M", 8_900_000_000),
			License: protocol.LocalLicense{Name: "Apache 2.0", URL: "https://www.apache.org/licenses/LICENSE-2.0"},
		},
		{
			ID: demoRetryID, Name: "QwQ 32B", Repo: "Qwen/QwQ-32B-GGUF", Revision: "demo-qwq-revision",
			Class: protocol.LocalClassMain, Params: 32_000_000_000, Context: 131072, Tools: true, Reasoning: true,
			State: protocol.LocalInstalled, Files: whole("qwq-32b-Q4_K_M.gguf", "Q4_K_M", 19_800_000_000),
			License: protocol.LocalLicense{Name: "Apache 2.0", URL: "https://www.apache.org/licenses/LICENSE-2.0"},
		},
		{
			ID: demoImportedID, Name: "tinystories-65m.F16.gguf", Repo: "local/7c1d0f52a9b3e604", Revision: "7c1d0f52a9b3e604",
			Class: protocol.LocalClassLight, Params: 65_000_000, Context: 512,
			State: protocol.LocalInstalled, Files: whole("tinystories-65m.F16.gguf", "F16", 130_000_000),
			Warning: demoTinyWarning(),
		},
		{
			ID: demoBrokenID, Name: "my-finetune.Q4_K_M.gguf", Repo: "local/19e4b07cd2a85f36", Revision: "19e4b07cd2a85f36",
			Class: protocol.LocalClassMain, Params: 7_000_000_000, Context: 32768, Tools: true,
			State: protocol.LocalBroken, Files: []protocol.LocalFile{{Name: "my-finetune.Q4_K_M.gguf", Role: protocol.LocalFileModel, Size: 4_700_000_000, Quant: "Q4_K_M"}},
			Error: i18n.T("The copy Rashin kept of this file no longer matches it."),
		},
	}
}

func demoTinyWarning() string {
	return i18n.T("This model was trained on 512 tokens of context and has no tool calling. Rashin can't use it to answer or act. Pick a model with tool calling and at least 8K context.")
}

func (s *server) localIndex(id string) int {
	for i := range s.data.snapshot.Local.Models {
		if s.data.snapshot.Local.Models[i].ID == id || protocol.ProviderRashinModels+"/"+s.data.snapshot.Local.Models[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *server) localChanged() {
	s.queueEvent(protocol.EvtLocalChanged, s.data.snapshot.Local)
}

// planLocal plans again from the settings as they stand, as the daemon does when it is asked for the models
func (s *server) planLocal() {
	models := &s.data.snapshot.Settings.Providers.Models
	if models.Overrides == nil && os.Getenv(demoStatesEnv) == "1" {
		// one model the user set by hand, so the fold has a state other than Automatic to show
		models.Overrides = map[string]protocol.LocalModelOverride{demoPartialID: {Device: protocol.BackendCPU, Context: 16384}}
		s.queueEvent(protocol.EvtSettingsChanged, s.data.snapshot.Settings)
	}
	demoPlanLocal(&s.data.snapshot.Local, *models)
}

func (s *server) refreshLocalProvider() {
	for i := range s.data.snapshot.Providers {
		p := &s.data.snapshot.Providers[i]
		if p.ID != protocol.ProviderRashinModels {
			continue
		}
		p.Running = s.data.snapshot.Local.Runtime.State == protocol.RuntimeReady
		p.Models, p.Available = 0, 0
		for _, model := range s.data.snapshot.Local.Models {
			if model.State == protocol.LocalInstalled {
				p.Models++
				p.Available++
			}
		}
		s.queueEvent(protocol.EvtProvidersChanged, protocol.ProvidersResult{Providers: s.data.snapshot.Providers})
		break
	}
}

func (s *server) syncLocalModels() {
	models := make([]protocol.ModelInfo, 0, len(s.data.models.Models))
	for _, local := range s.data.snapshot.Local.Models {
		if local.State != protocol.LocalInstalled {
			continue
		}
		models = append(models, protocol.ModelInfo{
			ID: protocol.ProviderRashinModels + "/" + local.ID, Provider: protocol.ProviderRashinModels,
			Name: local.Name, Tier: protocol.TierLocal, Context: local.Context, Params: local.Params,
			Tools: local.Tools, ToolsKnown: true, Vision: local.Vision, Audio: local.Audio,
			Reasoning: local.Reasoning, Light: local.Class == protocol.LocalClassLight, Available: true,
		})
	}
	for _, model := range s.data.models.Models {
		if model.Provider != protocol.ProviderRashinModels {
			models = append(models, model)
		}
	}
	s.data.models.Models = models
}

func (s *server) callLocal(method string, raw json.RawMessage) (any, error) {
	local := &s.data.snapshot.Local
	if method == protocol.MLocalStop {
		local.Runtime.State = protocol.RuntimeStopping
		s.localChanged()
		local.Runtime.State, local.Runtime.Address, local.Runtime.Loaded = protocol.RuntimeStopped, "", nil
		local.Runtime.ActiveModel, local.Runtime.LoadedMiB, local.Runtime.Plans = "", 0, nil
		s.localChanged()
		s.refreshLocalProvider()
		return local.Runtime, nil
	}
	return nil, protocol.Errorf(protocol.CodeUnsupported, "demo method %s is not implemented", method)
}

func (s *server) probeModel(raw json.RawMessage) (protocol.ModelProbeResult, error) {
	var p protocol.ModelProbeParams
	if err := decode(raw, &p); err != nil {
		return protocol.ModelProbeResult{}, err
	}
	id := p.Model
	if id == "" {
		id = protocol.RouteAuto
	}
	if protocol.IsRoute(id) {
		id = demoLocalID
	}
	for _, model := range s.data.models.Models {
		if model.ID != id {
			continue
		}
		answer := protocol.ModelProbeResult{OK: model.Available && model.Tools, Model: protocol.Choice{ID: model.ID, Name: model.Name}}
		if answer.OK {
			answer.Message = i18n.T("Ready")
			answer.Options = demoOptions(p.Options, model.Reasoning)
		} else {
			answer.Message = i18n.T("This model cannot run an agent here.")
		}
		return answer, nil
	}
	return protocol.ModelProbeResult{Message: i18n.T("This model is not available.")}, nil
}
