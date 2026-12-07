package demo

import (
	"slices"
	"testing"

	"ryoku/oni/app/internal/protocol"
)

// every pretended computer has to place every model the way the daemon's planner would: whole on a card,
// in shared graphics memory, partly on a card, on the processor, or not at all
func TestDemoHardwarePlansEveryModel(t *testing.T) {
	type model struct {
		name          string
		bytes, params int64
		trained       int
	}
	models := []model{
		{"2B", 1_392_000_000, 2_000_000_000, 32768},
		{"7B", 4_700_000_000, 7_000_000_000, 131072},
		{"14B", 8_900_000_000, 14_000_000_000, 131072},
		{"32B", 19_800_000_000, 32_000_000_000, 131072},
		{"tiny", 130_000_000, 65_000_000, 512},
	}
	card, shared, split, cpu, big, unsuitable := protocol.LocalVerdictCard, protocol.LocalVerdictShared, protocol.LocalVerdictSplit, protocol.LocalVerdictCPU, protocol.LocalVerdictTooBig, protocol.LocalVerdictUnsuitable
	want := map[string][]string{
		"":     {card, shared, split, split, unsuitable},
		"igpu": {shared, shared, cpu, big, unsuitable},
		"cpu":  {cpu, big, big, big, unsuitable},
		"big":  {card, card, card, split, unsuitable},
		"arc":  {card, card, card, split, unsuitable},
	}
	for hardware, verdicts := range want {
		t.Setenv(demoHardwareEnv, hardware)
		machine := demoMachineNow()
		for at, m := range models {
			plan := demoPlan(machine, m.bytes, m.params, m.trained, "", protocol.LocalModelOverride{})
			if plan.Verdict != verdicts[at] {
				t.Errorf("%q hardware, %s model: verdict %q, want %q (%+v)", hardware, m.name, plan.Verdict, verdicts[at], plan)
				continue
			}
			if plan.Reason == "" || plan.EstimatedMiB <= 0 || plan.Layers <= 0 || plan.GPULayers > plan.Layers {
				t.Errorf("%q hardware, %s model: plan says too little: %+v", hardware, m.name, plan)
			}
			if plan.Verdict == big {
				continue
			}
			if plan.Context > m.trained || !slices.Contains(plan.ContextOptions, plan.Context) {
				t.Errorf("%q hardware, %s model: context %d is not one it offers %v", hardware, m.name, plan.Context, plan.ContextOptions)
			}
			switch plan.Verdict {
			case cpu:
				if plan.Kind != protocol.LocalDeviceCPU || plan.GPULayers != 0 {
					t.Errorf("%q hardware, %s model: a processor plan names a card: %+v", hardware, m.name, plan)
				}
			case split:
				if plan.Kind != protocol.LocalDeviceDiscrete || plan.GPULayers < 1 || plan.GPULayers >= plan.Layers {
					t.Errorf("%q hardware, %s model: a partial plan is not partial: %+v", hardware, m.name, plan)
				}
			case shared:
				if plan.Kind != protocol.LocalDeviceIntegrated || plan.GPULayers != plan.Layers {
					t.Errorf("%q hardware, %s model: a shared plan is not whole on integrated graphics: %+v", hardware, m.name, plan)
				}
			case card:
				if plan.Kind != protocol.LocalDeviceDiscrete || plan.GPULayers != plan.Layers || plan.DeviceName == "" {
					t.Errorf("%q hardware, %s model: a card plan is not whole on a card: %+v", hardware, m.name, plan)
				}
			}
		}
	}
	t.Setenv(demoHardwareEnv, "")
	if plan := demoPlan(demoMachineNow(), 1_392_000_000, 2_000_000_000, 32768, "", protocol.LocalModelOverride{}); plan.Context != 32768 || plan.KVType != protocol.LocalKVF16 || plan.DeviceName != "NVIDIA GeForce RTX 4070" {
		t.Fatalf("the stock model on the hybrid laptop: %+v", plan)
	}
	if plan := demoPlan(demoMachineNow(), 130_000_000, 65_000_000, 512, "", protocol.LocalModelOverride{}); plan.Context != 512 {
		t.Fatalf("a model trained on 512 tokens was planned at %d", plan.Context)
	}
}

// the setting for every model and a model's own both move the plan, and the model's own wins
func TestDemoPlanFollowsTheDeviceSettingAndTheOverride(t *testing.T) {
	t.Setenv(demoHardwareEnv, "")
	machine := demoMachineNow()
	plan := func(device string, override protocol.LocalModelOverride) protocol.LocalPlan {
		return demoPlan(machine, 1_392_000_000, 2_000_000_000, 32768, device, override)
	}
	if got := plan(protocol.BackendCPU, protocol.LocalModelOverride{}); got.Kind != protocol.LocalDeviceCPU || got.Verdict != protocol.LocalVerdictCPU {
		t.Fatalf("Processor only for every model was not followed: %+v", got)
	}
	if got := plan(protocol.BackendCPU, protocol.LocalModelOverride{Device: "Vulkan1"}); got.Kind != protocol.LocalDeviceIntegrated || got.DeviceName != "AMD Radeon 780M" {
		t.Fatalf("the model's own device lost to the setting for all: %+v", got)
	}
	got := plan("", protocol.LocalModelOverride{Context: 16384, KVType: protocol.LocalKVQ8})
	if got.Context != 16384 || got.KVType != protocol.LocalKVQ8 || got.Kind != protocol.LocalDeviceDiscrete {
		t.Fatalf("a chosen context and cache were not used: %+v", got)
	}
	if got := plan("", protocol.LocalModelOverride{Context: 65536}); got.Context != 32768 {
		t.Fatalf("a context past what the model was trained on was planned: %+v", got)
	}
}
