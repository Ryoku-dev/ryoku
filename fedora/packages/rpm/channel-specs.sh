#!/usr/bin/env bash

# DNF and SRPM generation must see the same build requirements.
channel_specs() {
  local dir=${BASH_SOURCE[0]%/*} channel=$1 spec
  specs=()
  for spec in "$dir"/*.spec; do
    case $channel in
      testing|unstable-dev)
        if [[ -f $dir/testing/${spec##*/} ]]; then
          spec="$dir/testing/${spec##*/}"
        fi
        ;;
    esac
    specs+=("$spec")
  done
}
