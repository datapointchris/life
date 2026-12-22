#!/usr/bin/env bats
#
# ops/lib/urls.sh is the one place the {environment × service} grid is written,
# and these pin the URLs it produces.

setup() {
  REPO_ROOT="$(cd "$(dirname "$BATS_TEST_FILENAME")/.." && pwd)"
  source "$REPO_ROOT/ops/lib/urls.sh"
}

@test "the page and the API share one origin in every environment" {
  [ "$(life_service_url dev app)" = 'http://127.0.0.1:5173' ]
  [ "$(life_service_url dev api)" = "$(life_service_url dev app)" ]
  [ "$(life_service_url prod app)" = 'https://life.ichrisbirch.com' ]
  [ "$(life_service_url prod api)" = "$(life_service_url prod app)" ]
}

@test "the dev origin is the one docker-compose.dev.yml publishes the dev server on" {
  grep -qF '"127.0.0.1:5173:5173"' "$REPO_ROOT/docker-compose.dev.yml"
}

@test "an unknown service fails rather than inventing a URL" {
  run life_service_url prod dashboard
  [ "$status" -ne 0 ]
  [ -z "$output" ]
}

@test "an unknown environment fails rather than composing a hostname from it" {
  run life_service_url staging api
  [ "$status" -ne 0 ]
  [ -z "$output" ]
}

@test "LIFE_DOMAIN overrides the production domain" {
  LIFE_DOMAIN=example.com run life_service_url prod api
  [ "$output" = 'https://life.example.com' ]
}

@test "sourcing the library arms no shell options in the caller" {
  run bash -c 'before="$-"; source '"$REPO_ROOT"'/ops/lib/urls.sh; [ "$before" = "$-" ]'
  [ "$status" -eq 0 ]
}

@test "lifeops prints the dev and prod URLs the grid gives" {
  TERM='' run "$REPO_ROOT/ops/lifeops"
  [ "$status" -eq 0 ]
  [[ "$output" == *"Dev:  $(life_service_url dev app)"* ]]
  [[ "$output" == *"Prod: $(life_service_url prod app)"* ]]
}
