#!/usr/bin/env bash

# DNF and SRPM generation must see the same build requirements. Every channel
# builds the same specs.
# shellcheck disable=SC2034 # callers read specs
channel_specs() {
  specs=("${BASH_SOURCE[0]%/*}"/*.spec)
}
