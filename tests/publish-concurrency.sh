#!/usr/bin/env bash
# A started publish must run to the end. With cancel-in-progress, pushes 10 to
# 15 minutes apart cut off every unstable publish for 8 hours (Dec 15).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
for name in publish-repo publish-repo-void publish-repo-fedora; do
  grep -qx '  cancel-in-progress: false' "$root/.github/workflows/$name.yml" \
    || { echo "FAIL: $name.yml cancels a publish in progress" >&2; exit 1; }
done
echo "PASS: every publish runs to the end"
