#!/usr/bin/env bash
# Hyprdrive lives in its own repository: main for stable, unstable-dev for testing.
export package=ryoku-hyprdrive
export repo=https://github.com/Ryoku-dev/ryoku-hyprdrive.git
export source_name=hyprdrive
case ${RYOKU_CHANNEL:-local} in
  testing|unstable-dev) export branch=unstable-dev ;;
  *) export branch=main ;;
esac
source "$(dirname "$0")/hypr-plugin"
