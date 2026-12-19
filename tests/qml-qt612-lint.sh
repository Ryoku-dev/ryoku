#!/usr/bin/env bash
# Void ships Qt 6.11 while Arch and Fedora ship 6.12, so a QML property added
# in 6.12 loads on the dev box but kills the shell on Void (#1181). Reject the
# known 6.12-only names in shipped QML. The expanded state may still be set
# through a Binding on the attached object: a Binding only warns when the
# property is missing, a direct assignment refuses to load.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"

# Names from doc.qt.io/qt-6.12/newclasses612.html. Generic words (loops,
# values, stepSize, currentFrame, SearchField) also name local components or
# older APIs, so they are checked by hand, not banned here.
banned=(
  'Accessible\.(expanded|expandable)\b'
  'Accessible\.onShowOnScreenAction\b'
  'Qt\.escapeHtml\b'
  '\b(mutabilityGroup|finishBehavior|useCanvasPainter|instancingLodFactor|nativeVideoSource|showDotDot|skyboxMode|enableIBL|iblSampleCount|iblRenderFrames|radianceMapSize|labelPostFormat|sliceData|sliceLabels|valueMapping|valueMin|maximumFrameRate)[[:space:]]*:'
)

status=0
for pattern in "${banned[@]}"; do
  if hits=$(grep -rEn "$pattern" "$root/ryoku" "$root/docs/lithic/library/qml" --include='*.qml'); then
    printf '%s\n' "$hits"
    status=1
  fi
done
if (( status )); then
  printf 'qml-qt612-lint: Qt 6.12-only API in shipped QML; Void ships Qt 6.11.\n' >&2
  printf 'Set the state through a Binding on the attached object instead.\n' >&2
  exit 1
fi
printf 'qml-qt612-lint: no Qt 6.12-only API in shipped QML\n'
