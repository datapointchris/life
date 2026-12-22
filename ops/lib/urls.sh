#!/usr/bin/env bash
# shellcheck shell=bash
#
# The {environment × service} URL grid, sourced by ops/lifeops and
# ops/health-check.sh. Both need the same addresses, so both derive them here.
# The test stack has no row: Docker picks each checkout's ports, so `lifeops`
# reads them from the running stack.
#
# No `set` options: this is sourced into the caller's shell and the caller owns
# its own error strategy.

# The host production's page and API answer on. The Vue app and the API share
# life.<domain>, which the bare domain also serves.
# Globals:
#   LIFE_DOMAIN - defaults to ichrisbirch.com when unset
# Arguments:
#   $1 - environment: prod
#   $2 - service: api or app
# Outputs:
#   The hostname, on stdout
# Returns:
#   1 for any other environment or service, having written nothing
life_service_host() {
  case "$1:$2" in
    prod:app | prod:api) echo "life.${LIFE_DOMAIN:-ichrisbirch.com}" ;;
    *) return 1 ;;
  esac
}

# The URL a browser would use. In every environment the page and the API share
# one origin: the API's resource routes are under /api/v1 on it, and /health is
# at its root. In dev the Vite dev server publishes that origin on 127.0.0.1,
# and dev's OpenTelemetry Collector takes the browser's OTLP on its own port.
# Arguments:
#   $1 - environment: dev or prod
#   $2 - service: api, app, or otel (dev only)
# Outputs:
#   The URL, on stdout
# Returns:
#   1 for an unknown environment or service, having written nothing
life_service_url() {
  local host
  case "$1:$2" in
    dev:app | dev:api) echo 'http://127.0.0.1:5173' ;;
    dev:otel) echo 'http://127.0.0.1:14318' ;;
    *)
      host=$(life_service_host "$1" "$2") || return 1
      echo "https://${host}"
      ;;
  esac
}
