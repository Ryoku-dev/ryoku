# Power, heat, and battery

What actually governs power draw and temperature on a Ryoku laptop, which knobs
move the needle, and which ones only look like they do. Written against measured
behaviour on a reference machine, not vendor marketing.

Reference machine for every number below: ASUS ROG Zephyrus G14 GA402XV, Ryzen 9
7940HS (Zen 4 mobile) plus an RTX 4060 Mobile, `amd-pstate-epp` in `active` mode,
`power-profiles-daemon` running, kernel 7.1. Numbers are specific to that
chassis; the *shape* of the conclusions holds for AMD laptops generally.

## Low-battery alerts

Open **Ryoku Settings > System > Power & battery** (`Super+,`, or `ryoku-shell hub open power`) to enable alerts, set the warning
and critical percentages, enable either level independently, or send a test notification. Defaults are 25% and
10%. Both levels default to enabled; turn either one off for warning-only or
critical-only reminders. Warning accepts 5–50%; critical accepts 1–49% and must be below warning.
These settings are independent of hardware support for a charge ceiling.

While discharging, Ryoku sends “Battery low” at the warning level and “Battery
critical” at the critical level, with “Battery at N%. Connect your charger.”
Each level alerts once until AC power reconnects, which also clears any alert
still on screen or in the notification list. Starting below the critical
level sends only the critical alert. Delivery failures can retry without
consuming that alert. The service runs regardless of the selected subshell or
bar style or whether its battery indicator is visible.

Alerts use the normal notification system and respect Do Not Disturb, except
"Battery critical", which is a critical notification and shows through it
(Game Mode still holds it back, and turning off Critical alerts break through
under Settings › Desktop › Notifications & pop-ups holds it back too). The
native service replaces the separate low-battery reminders of the Python
subshell (a store item) while preserving its full-charge notification. If you
installed the Battery Alerts community add-on, disable its alerts when
enabling the native service to avoid duplicate reminders.

## The layers, from the one that matters most

1. **Which GPU renders your desktop.** On a hybrid laptop this dominates
   everything else. A discrete GPU that cannot sleep costs about 10 W all day.
2. **The panel.** A high-refresh, high-resolution panel is a constant, and blur
   and fractional scaling multiply it.
3. **The battery charge ceiling.** Not a power draw at all, but the single
   biggest lever on how long the battery lasts in *years*.
4. **The CPU power profile.** Real, but far smaller than people assume, and
   almost irrelevant under sustained load. See below.

## What the power profiles actually do

`power-profiles-daemon` owns the CPU side. Ryoku does not duplicate it. On the
reference machine each profile writes exactly this:

| Profile | `platform_profile` | ASUS thermal policy | EPP | Governor | `scaling_max_freq` |
|---|---|---|---|---|---|
| Power Saver | `quiet` | silent | `power` | `powersave` | 4001 MHz |
| Balanced | `balanced` | default | `balance_performance` | `powersave` | 5263 MHz |
| Performance | `performance` | overboost | `performance` | `performance` | 5263 MHz |

That is the whole of ppd's CPU-side effect. Power Saver's real effect there is
the 4001 MHz cap (nominal clock, no boost headroom) plus a quieter fan curve. It
changes burst and single-threaded behaviour, and it changes noise.

What it does **not** do is change the temperature the chip settles at under a
sustained all-core load. That is covered below.

### Ryoku's battery extras

While the laptop is on battery and the active profile is Power Saver, Ryoku can
also:

- lower the keyboard backlight to its lowest non-zero level;
- run each built-in panel at the advertised mode closest to 60 Hz without
  changing its resolution or other display settings;
- lower the screen backlight to 60% of its previous brightness.

All three are enabled by default. The **Dim the keyboard in Power Saver**,
**60 Hz in Power Saver** and **Dim the screen in Power Saver** switches on
Ryoku Settings > System > Power & battery control them separately. The changes are restored when AC
returns or Power Saver ends, unless you changed that value while the policy was
active; in that case Ryoku keeps your newer choice.

The savings depend on the hardware and starting levels. On the reference ROG
Zephyrus G14, full keyboard lighting cost about 3 W, moving the built-in panel
from 165 Hz to 60 Hz saved about 2.4 W, and moving screen brightness from 100%
to 40% saved about 4.5 W.

## Making the profiles yours

Those values are ppd's, not yours. **Ryoku Settings > System > Power & battery** (CPU tuning) lets
you define what each of the three profiles does, and Ryoku re-applies your
definition every time ppd switches:

|Knob|What it sets|
|---|---|
|Governor|`scaling_governor`|
|Energy preference|`energy_performance_preference`|
|Frequency ceiling|`scaling_max_freq`, as a percent of the boost ceiling|
|Fan / thermal policy|`/sys/firmware/acpi/platform_profile`|

The page edits a *definition*, not the live profile; it names which profile is
active so you can tell whether an edit is in effect now. Definitions live in
`~/.config/ryoku/power.json` under `profiles`, so they survive updates, and a
profile you never touch is left entirely to ppd.

From the terminal:

```sh
ryoku-power capabilities --json                        # what this machine exposes
ryoku-power profile set balanced epp balance_power
ryoku-power profile set balanced maxFreqPct 85
ryoku-power apply-profile balanced                     # or just switch profiles
```

Two hardware behaviours worth knowing, both measured here. The `performance`
governor **locks** the energy preference: while it is selected the kernel offers
only `performance`, so a definition that sets an energy preference without also
setting the governor cannot change it. And `cpuinfo_max_freq` is dynamic on
amd-pstate, so the frequency ceiling is stored as a percentage of the real boost
ceiling (`highest_perf / nominal_perf * nominal_freq`) rather than a raw kHz value
that would mean something different on other silicon.

## Why sustained load sits at 95 C, and why that is not a fault

Under a sustained all-core load this chip settles at 95 C regardless of what
software asks for. Measured, all-core busy loop, same load each run:

| Change | Result |
|---|---|
| `cpufreq/boost` 1 vs 0 | 95.1 C vs 95.0 C; 26.9 W vs 24.5 W |
| ASUS thermal policy silent / default / overboost | 95.0 C in all three; only fan speed moved, 2700 / 3200 / 5100 rpm |
| Package limits 35/65/80 W vs 15/25/35 W | 95.0 C and about 23 W both ways |

The package-limit writes were accepted and read back at the new values, and the
load was held for 150 s so a sustained limit had time to bind. Power did not
move. The firmware ignores them on this platform.

The conclusion is that the chip is **thermally** governed, not power governed. It
targets 95 C and rides it, and AMD documents Zen 4 as designed to operate there
continuously. `auto-cpufreq`, the usual reference for this kind of tuning,
[refuses to touch turbo at all when `amd_pstate` is in `active` mode](https://github.com/AdnanHodzic/auto-cpufreq)
for exactly this reason; the measurements above are why.

So: 95 C under a heavy sustained load is the hardware working as designed. The
only thing software changes there is how loud the fan is while it happens.

Idle temperature is a completely different story, and idle temperature is where a
laptop actually spends its life. See the next section.

## What actually saves battery

### The discrete GPU is the big one

On a laptop with a hardware MUX, the MUX decides whether the discrete GPU is
*able* to sleep. In discrete mode the internal panel is wired to the dGPU, so it
is pinned awake forever. On the reference machine, in discrete mode and with an
idle desktop:

- dGPU drawing 9.9 to 11.0 W and sitting at 62 C, doing nothing
- `power/runtime_suspended_time` of `0`: it had never once suspended since boot
- 26 % GPU utilisation while compositing an *empty* workspace

That parasitic heat is also why the CPU package reads 64 to 67 C at idle in Power
Saver. It is one chassis and one set of heatpipes; the dGPU heat-soaks the CPU.

Roughly 10 W of constant draw on a 60 Wh battery is on the order of half the
runtime. Nothing else on this page comes close.

Check your machine, and switch the MUX if it is costing you:

```sh
ryoku-gpu-mux status      # capability, current mode, is the panel on the dGPU
ryoku-gpu-mux set hybrid  # then reboot: the firmware re-routes the panel at POST
```

`ryoku doctor` reports this as *discrete GPU idle drain* when it detects the
condition. It never switches the MUX for you, because that re-routes your display
and needs a reboot.

**Why the MUX is the whole story.** NVIDIA's own driver documentation is explicit:
"the NVIDIA GPU will remain in an active state if it is driving a display". That
single sentence explains a `runtime_suspended_time` of `0` on a Discrete-mode
laptop. Runtime D3 is not broken and not disabled; it simply cannot engage while
the card drives the panel. Ask the driver directly:

```sh
cat /proc/driver/nvidia/gpus/<slot>/power
```

On a healthy Ada/Ampere laptop that reports `Runtime D3 status: Enabled
(fine-grained)`, which is the default on those notebooks. Fine-grained mode
tracks actual GPU *usage*, so merely having the device open does not keep the card
up: the documented blockers are driving a display and a running CUDA application.
A compositor holding `/dev/dri/cardN` is therefore not by itself a reason the card
stays awake.

**Blanking the screen is not a workaround.** NVIDIA's docs add that a
display-driving GPU can reach a low power state once the display is turned off,
but that caveat is gated on the X11 `HardDPMS` option and does not carry over to
Wayland. Measured here: 30 s with the panel blanked via `hyprctl dispatch dpms
off` left the card `active` with `runtime_suspended_time` still `0`. The
compositor keeps the CRTC configured, so the driver still counts the card as
driving a display. Only moving the panel off the dGPU releases it.

Supporting evidence that the D3 path itself is healthy on this hardware: the
dGPU's *audio* function (`...:00.1`) runtime-suspends normally and reports minutes
of suspended time, so ACPI and PCIe power management work on this device. Function
0 is held up by the display alone.

**Verify after the reboot** all the same, because "should" is not "did":

```sh
cat /sys/bus/pci/devices/<slot>/power/runtime_status   # want: suspended
```

If that still reads `active` with `runtime_suspended_time` at `0`, the same doctor
check fires again with a different message. It distinguishes the two real causes:
the driver reporting runtime D3 off (remedy is the
`NVreg_DynamicPowerManagement=0x02` module parameter) versus the card genuinely
being kept busy (remedy is finding the external display or CUDA process). Catching
that matters, because a silent "clean" report on a machine still paying the full
idle draw is the worst possible outcome.

The trade is real and yours to make: hybrid mode lets the dGPU sleep and costs
you the direct display path (and with it G-Sync, plus a few percent in games).
Discrete mode is the right answer for a machine that is always docked and
plugged in. Hybrid is the right answer for a laptop used as a laptop.

Note that `ryoku-gpu`, which pins Hyprland's render device via `AQ_DRM_DEVICES`,
is a *different* and lower layer. It cannot help here: in discrete mode the
integrated GPU has no connected connector at all, so pinning it would black-screen
the machine. The MUX has to change first.

### Cap the charge ceiling

Holding a lithium cell at 100 % is what wears it out. If the battery exposes a
charge limit, use it:

```sh
ryoku-power charge-limit get
ryoku-power charge-limit set 80
```

80 % is the usual sweet spot for a machine that lives on AC. Ryoku Settings > System > Power & battery
shows the same control when the laptop exposes either the standard kernel
threshold or a supported vendor battery-care interface. Firmware with fixed
choices shows only those choices instead of a slider.

The kernel returns "No data available" for the standard attribute until
something writes it once, so an unset limit reads as `unset` rather than as
`100`. The charge ceiling does not survive a reboot, so `ryoku-power apply`
runs at login to push a stored choice back.

This costs you some runtime per charge and buys back a large multiple of that
in cell lifetime. Clear the limit before a trip.

### PCIe link power

`ryoku-power aspm set powersave` lets idle PCIe links drop into lower power
states. The write is verified to apply on this hardware and causes no
instability, but the saving was not separately measured, so treat it as a small
bonus rather than a headline. Set it back to `default` if you ever suspect a
device is misbehaving after a link-state change.

## Closing the lid

By default a lid close on a laptop locks the session and suspends through
`ryoku-shell`'s secure transaction, so a machine shut in a bag sleeps. On AC with
an external display attached, Ryoku keeps running and hands the covered panel to
the external output instead.

Some people want the machine to keep running with the lid shut even without a
dock: a long build, a download, a compile while the laptop sits closed on a
shelf. Turn on **Keep running with the lid closed** in Settings › System ›
Power & battery under **Lid**, or in the Orpheus bar's power card. Running on
battery too is a Settings choice only, beside its warning. From a terminal:

```bash
ryoku-power lid set keepRunningOnAc true
```

With that on, a lid close locks the session and blanks the internal panel
instead of suspending; opening the lid lights it again and leaves the output
layout untouched. Under Lid > More options, **Only when plugged in** is on by
default, including for existing settings: closing the lid on battery suspends,
and unplugging while it is shut suspends at once. Turn this option off if you
deliberately want it to keep running on battery as well (for example, a build
away from an outlet). This can drain a battery or overheat a closed laptop in
a bag. The main switch still controls whether the feature runs at all, and a
failed lock always falls back to secure suspend. The equivalent command is:

```bash
ryoku-power lid set onlyWhenPluggedIn false
```

It is independent of Keep Awake: Keep Awake stops idle suspend, this stops the
lid-close suspend, and neither implies the other. `ryoku-clamshell status` shows
`keep-running=on|off` and `keep-running-battery=allowed|no`, and
`ryoku-power lid get` prints the policy.

## The desktop's own footprint

What the shell costs at idle is Ryoku's to fix, not the laptop's. Measured on
the reference box (7940HS + 4060, checkout build) on 2026-09-04, before and
after the fixes that ship in Onogoro 0.57.8:

| Where | Before | After | What it was |
|---|---|---|---|
| `$XDG_RUNTIME_DIR` (tmpfs, so RAM) | 4.3 GB, 100% full | 3 MB | Quickshell keeps two unbounded logs per instance and never removes a dead instance; one warning storm wrote 4.3 GB and 113 dead instances kept theirs. The shell daemon now prunes dead instances and caps a live log at 32 MB. |
| Wallpaper picker, hidden | 410 MB | 164 MB | The picker's QML tree was built at daemon boot and kept for the session. It is built on the first Super+W and torn down after close; the process stays warm, a reopen takes 36 ms. |
| `bluetoothctl` processes | grew without bound | 0 | The bar widget polled `bluetoothctl` every few seconds even when hidden and with no adapter, and each poll orphaned the last. The widget reads BlueZ over D-Bus now and runs nothing in the background. |
| `makoctl mode` every 1.5 s | a failing spawn per tick | none | Polled on boxes without mako. Gone. |

The October 2026 pass (`docs/performance.md` has the method and every number)
took the next layer off. On the same box, an idle desktop went from about 5,800
process launches a minute to 13, playing music from 81% to 60% of a core for
the base desktop with Orpheus (64% to 48% for the shell itself), and the RTX
4060 from 16 W to 10.6 W while music plays. The bar styles, desktop widgets and
Shima's iNiR services share one C++ cava feed (the line visualizer keeps its own), the
Python waveform capture that ran even in silence is gone, system stats come from
one native sampler, Orpheus rests at bar height, and a still wallpaper no longer
loads the video stack (about 60 MB of the shell's memory).

A second pass took the desktop at rest, nothing moving, close to quiet: the
shell from 5.1% of a core and 172 wakeups a second to 0.4% and 12, its windows
from 1.8 frames a second to 0.8, the shell daemon from 125 wakeups a second to
35, and the RTX 4060's utilisation from 5.9% to 0.9%. Hidden surfaces no longer
redraw once a second, system readouts pause while the screen is locked or off,
the daemons wait on events instead of polling, and the wallpaper picker frees
its memory a minute after it closes.

What is left, in the order to take it:

1. Animated content inside a layer presents two frames per change; Orpheus's
   translucent body and the desktop visualizer pay it while music plays.
2. The desktop visualizer widget redraws the full-screen desktop surface for
   every frame it draws.
3. The shell process holds about 600 MB, and every mapped window adds its own
   render thread, GL context and swapchain: fewer, smaller surfaces is the lever.
4. On battery, Perf.qml already freezes the visualizer and the pill; the video
   wallpaper decode rate and the blur behind overlays should follow the same
   `lowPower` flag.

How to measure before claiming a win: `bin/ryoku-dev-perf-baseline` (per
process PSS, CPU, wakeups, GPU and power; `--spawns` for launches, `--surfaces`
for frames per surface), `df -h $XDG_RUNTIME_DIR` for the log tmpfs, and
`top -H -p $(pgrep -x qs)` for the thread that is awake.

## What Ryoku deliberately does not ship

These were implemented, measured, and rejected. They are recorded here so nobody
spends the afternoon again:

- **Dynamic turbo/boost gating** (the `auto-cpufreq` strategy). Measured as a
  placebo under `amd_pstate=active`: 95.1 C vs 95.0 C. `auto-cpufreq` declines to
  do it on this driver too.
- **CPU package power limits** (`ppt_pl1_spl` and friends). Writes are accepted
  and read back, and the firmware ignores them. A knob that reports success and
  changes nothing is worse than no knob.
- **A second CPU governor daemon.** ppd stays the one thing that decides which
  profile is active. Ryoku does set the governor, EPP, frequency ceiling and
  platform profile -- that is the profile programmer above -- but it does so by
  reacting to ppd's own profile-changed signal and writing on top, never by
  polling or by competing for ownership. A rival daemon would fight ppd on every
  switch and neither would win predictably.

If you are tempted to add one of these, measure first: hold a real all-core load
for at least two minutes, and read package power, not just clock speed.

## Checking your own machine

```sh
ryoku doctor --check                  # read-only; reports a dGPU pinned awake
ryoku-gpu-mux status                  # is the dGPU pinned awake by the MUX
ryoku-power status                    # charge ceiling and ASPM
ryoku-shell powerprofiles state | jq -r '.active_profile'  # tuned-ppd or power-profiles-daemon
cat /proc/driver/nvidia/gpus/*/power  # the driver's own runtime D3 verdict
cat /sys/bus/pci/devices/*/power/runtime_status   # did the dGPU actually sleep
cat /sys/class/hwmon/hwmon*/temp1_input   # package temperature, millidegrees
nvidia-smi --query-gpu=power.draw,temperature.gpu --format=csv  # dGPU idle cost
```

A healthy idle laptop has the dGPU suspended (or absent), a charge ceiling set if
it lives on AC, and a package temperature well under 60 C. If the dGPU reports
several watts while you are reading text, start at the MUX.
