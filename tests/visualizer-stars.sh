#!/usr/bin/env bash
set -euo pipefail

root=${RYOKU_PATH:-$(cd "$(dirname "$0")/.." && pwd)}
viz="$root/ryoku/shell/quickshell/shell/modules/visualizer"
starfield="$viz/Starfield.qml"
view="$viz/VisualizerView.qml"
inline="$viz/InlineVisualizer.qml"
desktop="$root/ryoku/shell/quickshell/shell/modules/desktop/Desktop.qml"
shader="$viz/shaders/stars.frag"
qsb="$viz/shaders/stars.frag.qsb"
testjs="$viz/lib/stars.test.mjs"

fail() { printf 'visualizer stars: %s\n' "$*" >&2; exit 1; }

[[ -s $shader ]] || fail 'missing stars.frag'
[[ -s $qsb ]] || fail 'missing compiled stars.frag.qsb'
grep -Fq 'ShaderEffect' "$starfield" || fail 'Starfield.qml does not use ShaderEffect'
! grep -Fq 'Canvas {' "$starfield" || fail 'Starfield.qml still uses CPU Canvas'
grep -Fq 'stars.frag.qsb' "$starfield" || fail 'Starfield.qml does not load stars.frag.qsb'
grep -Fq 'musicActive: !root.follows && motion.sourceSounding' "$view" || fail 'VisualizerView does not gate stars on live audio'
grep -Fq 'depthFor: _ => root.stageOn ? 1.2 : 0' "$desktop" || fail 'Desktop.qml does not place stars above StageBackdrop and behind widgets'
grep -Fq 'dark: Performance.dark' "$view" || fail 'VisualizerView does not pass dark state to stars'
grep -Fq 'frozen: Performance.visualizerFrozen' "$view" || fail 'VisualizerView does not pass idle/frozen state to stars'
grep -Fq 'property string filter: "all"' "$inline" || fail 'InlineVisualizer missing filter property'
grep -Fq 'filter: "stars"' "$desktop" || fail 'Desktop.qml does not mount stars behind widgets'
grep -Fq 'filter: "other"' "$desktop" || fail 'Desktop.qml does not exclude stars from upper visualizer hosts'

node --test "$testjs" >/dev/null || fail 'stars.test.mjs failed'

echo 'visualizer stars: PASS'
