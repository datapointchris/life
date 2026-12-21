#!/usr/bin/env bash
# shellcheck shell=bash
#
# The compose project name of a checkout's own test stack, sourced by
# ops/lifeops, by CI's e2e job and by tests/lifeops-test-stack.bats.
#
# No `set` options: this is sourced into the caller's shell and the caller owns
# its own error strategy.

# The hash is of the whole path, because checkouts can share a directory name:
# every fleet worker's is `tree`. Compose project names take lowercase letters,
# digits, `-` and `_`.
# Arguments:
#   $1 - the checkout's absolute path
# Outputs:
#   life-test-<directory>-<hash of the path>, on stdout
life_test_project_name() {
  local directory path_hash
  directory=$(basename "$1" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_\n-' '-')
  path_hash=$(printf '%s' "$1" | sha256sum | cut -c1-8)
  echo "life-test-${directory}-${path_hash}"
}
