package doctor

import (
	"errors"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func TestPlanGpuPin(t *testing.T) {
	noDisable := func() error { t.Fatal("disable must not run"); return nil }
	noPersist := func() error { t.Fatal("persist must not run"); return nil }
	noRefresh := func() error { t.Fatal("refresh must not run"); return nil }

	t.Run("probe failure is silent", func(t *testing.T) {
		r := planGpuPin("", errors.New("exec: not found"), true, noDisable, noPersist, noRefresh)
		if r.status != recOK {
			t.Fatalf("status = %v, want ok", r.status)
		}
	})

	t.Run("ok verdict passes", func(t *testing.T) {
		r := planGpuPin("ok", nil, true, noDisable, noPersist, noRefresh)
		if r.status != recOK {
			t.Fatalf("status = %v, want ok", r.status)
		}
	})

	t.Run("forced pin is kept", func(t *testing.T) {
		r := planGpuPin("forced", nil, false, noDisable, noPersist, noRefresh)
		if r.status != recOK || !strings.Contains(r.detail, "RYOKU_GPU_FORCE") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("unsafe panel pin reports in check mode", func(t *testing.T) {
		r := planGpuPin("unsafe-pin 0000:02:00.0", nil, true, noDisable, noPersist, noRefresh)
		if r.status != recWouldFix {
			t.Fatalf("status = %v, want would-fix", r.status)
		}
		for _, want := range []string{"0000:02:00.0", "cross-GPU", "ryoku-gpu disable", "next Hyprland login"} {
			if !strings.Contains(r.detail, want) {
				t.Fatalf("detail %q missing %q", r.detail, want)
			}
		}
	})

	t.Run("unsafe panel pin repairs in apply mode", func(t *testing.T) {
		ran := false
		r := planGpuPin("unsafe-pin 0000:02:00.0", nil, false, func() error { ran = true; return nil }, noPersist, noRefresh)
		if !ran || r.status != recFixed {
			t.Fatalf("ran=%v status=%v", ran, r.status)
		}
		if !strings.Contains(r.detail, "panel-safe renderer") {
			t.Fatalf("detail = %q", r.detail)
		}
	})

	t.Run("stale pin reports in check mode", func(t *testing.T) {
		r := planGpuPin("stale-pin 0000:01:00.0", nil, true, noDisable, noPersist, noRefresh)
		if r.status != recWouldFix {
			t.Fatalf("status = %v, want would-fix", r.status)
		}
		for _, want := range []string{"0000:01:00.0", "ryoku-gpu disable", "next Hyprland login"} {
			if !strings.Contains(r.detail, want) {
				t.Fatalf("detail %q missing %q", r.detail, want)
			}
		}
	})

	t.Run("stale pin repairs in apply mode", func(t *testing.T) {
		ran := false
		r := planGpuPin("stale-pin 0000:01:00.0", nil, false, func() error { ran = true; return nil }, noPersist, noRefresh)
		if !ran || r.status != recFixed {
			t.Fatalf("ran=%v status=%v", ran, r.status)
		}
	})

	t.Run("failed repair says so", func(t *testing.T) {
		r := planGpuPin("stale-pin 0000:01:00.0", nil, false, func() error { return errors.New("denied") }, noPersist, noRefresh)
		if r.status != recFailed || !strings.Contains(r.detail, "ryoku-gpu disable") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("missing pin reports in check mode", func(t *testing.T) {
		r := planGpuPin("missing-pin", nil, true, noDisable, noPersist, noRefresh)
		if r.status != recWouldFix || !strings.Contains(r.detail, "ryoku-gpu persist") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("missing pin repairs in apply mode", func(t *testing.T) {
		ran := false
		r := planGpuPin("missing-pin", nil, false, noDisable, func() error { ran = true; return nil }, noRefresh)
		if !ran || r.status != recFixed {
			t.Fatalf("ran=%v status=%v", ran, r.status)
		}
	})

	t.Run("failed persist says so", func(t *testing.T) {
		r := planGpuPin("missing-pin", nil, false, noDisable, func() error { return errors.New("denied") }, noRefresh)
		if r.status != recFailed || !strings.Contains(r.detail, "ryoku-gpu persist") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("old cursor pin reports in check mode", func(t *testing.T) {
		r := planGpuPin("old-cursor 0000:02:00.0", nil, true, noDisable, noPersist, noRefresh)
		if r.status != recWouldFix || !strings.Contains(r.detail, "0000:02:00.0") || !strings.Contains(r.detail, "ryoku-gpu refresh") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("old cursor pin is rewritten, never unpinned", func(t *testing.T) {
		ran := false
		r := planGpuPin("old-cursor 0000:02:00.0", nil, false, noDisable, noPersist, func() error { ran = true; return nil })
		if !ran || r.status != recFixed {
			t.Fatalf("ran=%v status=%v", ran, r.status)
		}
	})

	t.Run("failed refresh says so", func(t *testing.T) {
		r := planGpuPin("old-cursor 0000:02:00.0", nil, false, noDisable, noPersist, func() error { return errors.New("denied") })
		if r.status != recFailed || !strings.Contains(r.detail, "ryoku-gpu refresh") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("unknown verdict warns", func(t *testing.T) {
		r := planGpuPin("whatever", nil, true, noDisable, noPersist, noRefresh)
		if r.status != recWarn {
			t.Fatalf("status = %v, want warn", r.status)
		}
	})
}

func TestGpuPinCapabilityIncludesInstalledInactiveProvider(t *testing.T) {
	capable := ""
	for _, name := range wm.Providers() {
		if wm.GpuPinFile(name) != "" {
			capable = name
			break
		}
	}
	if capable == "" {
		t.Fatal("wm seam exposes no render-pin provider")
	}

	oldInstalled := gpuPinProviderInstalled
	t.Cleanup(func() { gpuPinProviderInstalled = oldInstalled })
	gpuPinProviderInstalled = func(name string) bool { return name == capable }
	if !gpuPinSupported() {
		t.Fatal("an installed render-pin provider must be audited even while inactive")
	}

	gpuPinProviderInstalled = func(string) bool { return false }
	if gpuPinSupported() {
		t.Fatal("a host with no installed render-pin provider must be neutral")
	}
}

func TestReconcileGpuPinIsNeutralWithoutCapability(t *testing.T) {
	oldSupported, oldVerdict := gpuPinSupported, gpuPinVerdict
	t.Cleanup(func() { gpuPinSupported, gpuPinVerdict = oldSupported, oldVerdict })
	gpuPinSupported = func() bool { return false }
	gpuPinVerdict = func() (string, error) {
		t.Fatal("unsupported compositor must not be probed")
		return "", nil
	}

	if r := reconcileGpuPin(false); r.status != recOK {
		t.Fatalf("unsupported compositor = %s %q, want neutral", r.status.label(), r.detail)
	}
}
