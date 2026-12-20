#!/usr/bin/env bats
#
# The web image's Caddyfile is the whole of production's routing: every path
# on life's hosts reaches it. The dev and test stacks serve the page from
# Vite, so the e2e suite never runs it. This runs it in the Caddy image the web
# image is built on, beside a stand-in API that answers with the path and the
# Remote-User it was sent.

setup_file() {
  export BATS_NO_PARALLELIZE_WITHIN_FILE=true
  REPO_ROOT="$(cd "$(dirname "$BATS_TEST_FILENAME")/.." && pwd -P)"
  local base
  base=$(sed -n 's/^FROM \(caddy:[^ ]*\).*/\1/p' "$REPO_ROOT/web/Dockerfile")
  SITE="$BATS_FILE_TMPDIR/site"
  mkdir -p "$SITE/srv/assets" "$SITE/srv/fonts"
  echo '<html>the page</html>' >"$SITE/srv/index.html"
  echo 'built' >"$SITE/srv/assets/index-abc123.js"
  echo 'font' >"$SITE/srv/fonts/mono.woff2"
  cat >"$SITE/Caddyfile" <<'EOF'
import /etc/caddy/Caddyfile.docker
:9000 {
	respond "api {path} remote-user={header.Remote-User}"
}
EOF
  export WEB_CONTAINER="life-web-caddyfile-routes-$$"
  docker run -d --rm --name "$WEB_CONTAINER" -p 127.0.0.1::8080 \
    -e LIFE_API_UPSTREAM=127.0.0.1:9000 \
    -v "$REPO_ROOT/web/Caddyfile.docker:/etc/caddy/Caddyfile.docker:ro" \
    -v "$SITE/Caddyfile:/etc/caddy/Caddyfile:ro" \
    -v "$SITE/srv:/srv:ro" \
    "$base" caddy run --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null
  WEB="http://$(docker port "$WEB_CONTAINER" 8080/tcp | head -n 1)"
  export WEB
  local tries=0
  until curl -fsS -o /dev/null "$WEB/"; do
    ((++tries < 50)) || {
      docker logs "$WEB_CONTAINER"
      return 1
    }
    sleep 0.1
  done
}

teardown_file() {
  docker rm -f "$WEB_CONTAINER" >/dev/null 2>&1 || true
}

@test "the API's paths reach the API, and only /api keeps the edge's identity headers" {
  run curl -fsS -H 'Remote-User: admin@example.com' "$WEB/api/v1/tasks"
  [ "$output" = "api /api/v1/tasks remote-user=admin@example.com" ]

  run curl -fsS -H 'Remote-User: admin@example.com' "$WEB/health"
  [ "$output" = "api /health remote-user=" ]

  run curl -fsS -H 'Remote-User: admin@example.com' "$WEB/.well-known/oauth-protected-resource"
  [ "$output" = "api /.well-known/oauth-protected-resource remote-user=" ]
}

@test "every other path is the page, never cached, under production's CSP" {
  headers=$(curl -fsS -D - -o "$BATS_TEST_TMPDIR/body" "$WEB/tasks/42")
  [ "$(cat "$BATS_TEST_TMPDIR/body")" = '<html>the page</html>' ]
  [[ "$headers" == *"Cache-Control: no-cache, no-store, must-revalidate"* ]]
  [[ "$headers" == *"Content-Security-Policy: default-src 'self';"*"connect-src 'self' https://otel.ichrisbirch.com;"* ]]
}

@test "a built asset is cached a year, and a name no release holds answers 404" {
  headers=$(curl -fsS -D - -o /dev/null "$WEB/assets/index-abc123.js")
  [[ "$headers" == *"Cache-Control: public, max-age=31536000, immutable"* ]]

  run curl -s -o /dev/null -w '%{http_code}' "$WEB/assets/index-gone.js"
  [ "$output" = 404 ]
}

@test "the projects page forwards to the projects app" {
  run curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "$WEB/projects/7"
  [ "$output" = "301 https://projects.ichrisbirch.com/projects/7" ]
}
