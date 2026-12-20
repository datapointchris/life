#!/usr/bin/env bash
#
# Blue/green deployment script for life
#
# Deploys the opposite color from what's currently live, verifies health and
# smoke tests, then atomically switches Traefik routing. If anything fails
# before the switch, the live containers are never touched.
#
# Images are built by GHA (.github/workflows/release.yml) and pushed to
# ghcr.io/datapointchris/{life,life-web}. docker-compose.app.yml names them, and
# this script pulls them — it does not build locally.
#
# It deploys the directory it sits in, and reads no git. The release's deploy
# directory holds every file it reads, and the deploy that runs it writes that
# directory in place first. A checkout of the repo works the same way.
#
# Flow:
#   1. Acquire deploy lock (prevents concurrent deploys)
#   2. Decrypt secrets
#   3. Determine which color to deploy (opposite of live)
#   4. Ensure infrastructure (Traefik, PostgreSQL, Redis) is running
#   5. Pull new images and start new color containers
#   6. Wait for health checks, then run database migrations
#   7. Run smoke tests, which need the migrated schema to pass
#   8. Switch Traefik routing to new color
#   9. Grace period, then tear down old color
#
# Usage:
#   DEPLOY_VERSION=<version> DEPLOY_REVISION=<commit> ./scripts/deploy-homelab.sh
#
# DEPLOY_VERSION names the release, such as sha-<first 12 of the commit>, and
# DEPLOY_REVISION its commit. The log and the Slack message name each, and
# `unknown` for one not set.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
INSTALL_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
LOG_DIR="${INSTALL_DIR}/logs"
LOG_FILE="${LOG_DIR}/deploy.log"
VERSION="${DEPLOY_VERSION:-unknown}"
REVISION="${DEPLOY_REVISION:-unknown}"

LOCK_FILE="/var/lock/life-deploy.lock"
STATE_DIR="/var/lib/life"
STATE_FILE="${STATE_DIR}/bluegreen-state"
COMPOSE_INFRA="docker compose --project-name life-infra -f docker-compose.infra.yml"
GRACE_PERIOD=30

mkdir -p "$LOG_DIR"
mkdir -p "$STATE_DIR"

# Source structured logging library
source "${SCRIPT_DIR}/bash-lib/logging.sh"

# Track deployment state for cleanup
DEPLOY_STARTED=false
DEPLOY_SUCCESS=false
DEPLOY_START_TIME=""
FAILURE_STEP=""
FAILURE_OUTPUT=""
LIVE_COLOR=""
DEPLOY_COLOR=""
LOCK_HELD=false
DATABASE=""
ROLE_PASSWORDS_BEFORE=""
ROLES_CONVERGED=false

# --remove-orphans on every up and down, because removing a service from
# docker-compose.app.yml otherwise leaves its container running forever: neither
# verb reaps what the compose file no longer mentions. The MCP server was retired
# on 2026-07-24 and icb-blue-mcp was still up two weeks later, restart=always,
# invisible to every deploy since. Scoped to one color's project, so it can only
# ever touch that color — life-infra is a different project and is not reachable
# from here.
compose_app() {
  local color="$1"
  shift
  DEPLOY_COLOR="$color" docker compose --project-name "life-${color}" -f docker-compose.app.yml "$@"
}

compose_app_up() {
  compose_app "$1" up -d --remove-orphans
}

compose_app_down() {
  compose_app "$1" down --remove-orphans
}

cleanup() {
  local exit_code=$?

  if [[ "$DEPLOY_STARTED" == "true" && "$DEPLOY_SUCCESS" != "true" ]]; then
    log_error "deployment_failed" \
      "exit_code" "$exit_code" \
      "step" "${FAILURE_STEP:-unknown}" \
      "version" "$VERSION" \
      "revision" "$REVISION" \
      "live_color" "${LIVE_COLOR:-unknown}" \
      "deploy_color" "${DEPLOY_COLOR:-unknown}" | tee -a "$LOG_FILE"

    # Clean up failed deploy containers (live containers stay untouched)
    if [[ -n "$DEPLOY_COLOR" ]]; then
      log_info "cleaning_up_failed_deploy" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
      compose_app_down "$DEPLOY_COLOR" 2>/dev/null || true
    fi

    local live_state="still serving"
    if [[ "$ROLES_CONVERGED" == "true" ]]; then
      if restore_role_passwords; then
        live_state="still serving, its database logins restored"
        log_info "role_passwords_restored" | tee -a "$LOG_FILE"
      else
        live_state="DOWN: the convergence changed its database login, and restoring it failed"
        log_error "role_passwords_restore_failed" | tee -a "$LOG_FILE"
      fi
    fi

    local message="*Version:* \`${VERSION}\`"
    message+="\n*Commit:* \`${REVISION}\`"
    message+="\n*Step Failed:* ${FAILURE_STEP:-unknown}"
    message+="\n*Exit Code:* $exit_code"
    message+="\n*Live Color:* ${LIVE_COLOR:-unknown} (${live_state})"

    local context=""
    if [[ -n "$FAILURE_OUTPUT" ]]; then
      local truncated_output="${FAILURE_OUTPUT: -500}"
      context="*Error Output:*\n\`\`\`${truncated_output}\`\`\`"
    fi
    context+="\n\n*Logs:* \`${LOG_DIR}/\`"

    notify_slack "failure" "$message" "$context"
  fi

  # Released last, so no other deploy starts while this one is still undoing
  # itself, and only by the deploy that holds it.
  if [[ "$LOCK_HELD" == "true" ]]; then
    rmdir "$LOCK_FILE" 2>/dev/null || true
  fi
}
trap cleanup EXIT

acquire_lock() {
  if ! mkdir "$LOCK_FILE" 2>/dev/null; then
    log_warn "deploy_already_running" "lock" "$LOCK_FILE" | tee -a "$LOG_FILE"
    # Not a failure — another deploy is handling it
    DEPLOY_STARTED=false
    exit 0
  fi
  LOCK_HELD=true
  log_info "lock_acquired" | tee -a "$LOG_FILE"
}

check_prerequisites() {
  FAILURE_STEP="prerequisites"
  if ! command -v docker &>/dev/null; then
    FAILURE_OUTPUT="Docker command not found"
    log_error "prerequisite_failed" "reason" "docker_not_found" | tee -a "$LOG_FILE"
    exit 1
  fi

  if ! command -v jq &>/dev/null; then
    FAILURE_OUTPUT="jq not found — needed for smoke test validation"
    log_error "prerequisite_failed" "reason" "jq_not_found" | tee -a "$LOG_FILE"
    exit 1
  fi
}

decrypt_secrets() {
  FAILURE_STEP="decrypt_secrets"
  log_info "secrets_decrypt_started" | tee -a "$LOG_FILE"
  cd "$INSTALL_DIR"

  if ! command -v sops &>/dev/null; then
    FAILURE_OUTPUT="sops not found - install from https://github.com/getsops/sops/releases"
    log_error "sops_not_found" | tee -a "$LOG_FILE"
    exit 1
  fi

  if [[ ! -f "secrets/secrets.prod.enc.env" ]]; then
    FAILURE_OUTPUT="Encrypted secrets file not found: secrets/secrets.prod.enc.env"
    log_error "secrets_file_missing" | tee -a "$LOG_FILE"
    exit 1
  fi

  # Readable by its owner alone, because it holds every production secret.
  # Redirecting into a file keeps the mode it already has, so it is set too.
  if ! (umask 077 && sops decrypt secrets/secrets.prod.enc.env >.env && chmod 600 .env) 2>&1; then
    FAILURE_OUTPUT="Failed to decrypt - check age key at ~/.config/sops/age/keys.txt"
    log_error "secrets_decrypt_failed" | tee -a "$LOG_FILE"
    exit 1
  fi

  log_info "secrets_decrypt_completed" | tee -a "$LOG_FILE"
}

determine_colors() {
  FAILURE_STEP="determine_colors"

  if [[ -f "$STATE_FILE" ]]; then
    LIVE_COLOR=$(cat "$STATE_FILE")
  else
    # First deploy — no live color yet, default to deploying blue
    LIVE_COLOR=""
  fi

  if [[ "$LIVE_COLOR" == "blue" ]]; then
    DEPLOY_COLOR="green"
  else
    DEPLOY_COLOR="blue"
  fi

  log_info "colors_determined" \
    "live" "${LIVE_COLOR:-none}" \
    "deploy" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
}

ensure_infra_running() {
  FAILURE_STEP="infra_startup"
  log_info "infra_check_started" | tee -a "$LOG_FILE"
  cd "$INSTALL_DIR"

  # Start infra if not already running (idempotent). The superuser's password comes from the
  # roles secrets file, which no app container reads.
  if ! sops exec-env secrets/secrets.postgres-roles.prod.enc.env "$COMPOSE_INFRA up -d" 2>&1 | tee -a "$LOG_FILE"; then
    FAILURE_OUTPUT="Failed to start infrastructure services"
    log_error "infra_startup_failed" | tee -a "$LOG_FILE"
    exit 1
  fi

  # Wait for postgres and redis to be healthy
  local max_wait=60
  local interval=5
  local waited=0

  while [[ $waited -lt $max_wait ]]; do
    local pg_health redis_health
    pg_health=$(docker inspect --format='{{.State.Health.Status}}' life-infra-postgres 2>/dev/null || echo "missing")
    redis_health=$(docker inspect --format='{{.State.Health.Status}}' life-infra-redis 2>/dev/null || echo "missing")

    if [[ "$pg_health" == "healthy" && "$redis_health" == "healthy" ]]; then
      log_info "infra_healthy" "waited_seconds" "$waited" | tee -a "$LOG_FILE"
      return 0
    fi

    sleep $interval
    waited=$((waited + interval))
  done

  FAILURE_OUTPUT="Infrastructure not healthy after ${max_wait}s. postgres=${pg_health}, redis=${redis_health}"
  log_error "infra_not_healthy" "waited_seconds" "$waited" | tee -a "$LOG_FILE"
  exit 1
}

pull_new_images() {
  FAILURE_STEP="pull"
  log_info "pull_started" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
  cd "$INSTALL_DIR"

  local pull_log
  pull_log="${LOG_DIR}/pull-$(date +%Y%m%d-%H%M%S).log"

  if ! compose_app "$DEPLOY_COLOR" pull 2>&1 | tee "$pull_log"; then
    FAILURE_OUTPUT=$(tail -30 "$pull_log")
    log_error "pull_failed" "color" "$DEPLOY_COLOR" "log" "$pull_log" | tee -a "$LOG_FILE"
    exit 1
  fi

  # Keep only last 5 pull logs
  # shellcheck disable=SC2012
  ls -t "${LOG_DIR}"/pull-*.log 2>/dev/null | tail -n +6 | xargs -r rm -f

  log_info "pull_completed" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
}

start_new_containers() {
  FAILURE_STEP="start_containers"
  log_info "containers_starting" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
  cd "$INSTALL_DIR"

  if ! compose_app_up "$DEPLOY_COLOR" 2>&1 | tee -a "$LOG_FILE"; then
    FAILURE_OUTPUT="Failed to start ${DEPLOY_COLOR} containers"
    log_error "containers_start_failed" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
    exit 1
  fi

  log_info "containers_started" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
}

wait_for_healthy() {
  FAILURE_STEP="health_check"
  local max_wait=90
  local interval=5
  local waited=0
  local services="life-${DEPLOY_COLOR}-api life-${DEPLOY_COLOR}-web"

  log_info "waiting_for_healthy" "color" "$DEPLOY_COLOR" "max_wait" "$max_wait" | tee -a "$LOG_FILE"

  while [[ $waited -lt $max_wait ]]; do
    local all_healthy=true

    for service in $services; do
      local health
      health=$(docker inspect --format='{{.State.Health.Status}}' "$service" 2>/dev/null || echo "missing")

      if [[ "$health" != "healthy" ]]; then
        all_healthy=false
        break
      fi
    done

    if [[ "$all_healthy" == "true" ]]; then
      log_info "containers_healthy" "color" "$DEPLOY_COLOR" "waited_seconds" "$waited" | tee -a "$LOG_FILE"
      return 0
    fi

    sleep $interval
    waited=$((waited + interval))
  done

  # Log container statuses for debugging
  local container_statuses
  container_statuses=$(docker ps --format '{{.Names}}: {{.Status}}' | grep "life-${DEPLOY_COLOR}" || echo "no containers")
  FAILURE_OUTPUT="Containers not healthy after ${max_wait}s. Status: $container_statuses"
  log_error "containers_not_healthy" "color" "$DEPLOY_COLOR" "waited_seconds" "$waited" | tee -a "$LOG_FILE"
  exit 1
}

# The API and the scheduler log in as life_app, which this creates on its first
# run, so it runs before the new color starts. It also sets the owner's and the
# superuser's passwords from secrets/secrets.postgres-roles.prod.enc.env, which
# no container is handed.
# Each role's stored password verifier, as the statements that set it back. Postgres stores a
# verifier given to ALTER ROLE ... PASSWORD as it is, so no password is read or held.
save_role_passwords() {
  docker exec life-infra-postgres psql -U postgres -d "$DATABASE" -XAtq -v ON_ERROR_STOP=1 -c \
    "SELECT format('ALTER ROLE %I PASSWORD %L;', rolname, rolpassword) FROM pg_authid
     WHERE rolname IN (session_user, current_database(), current_database() || '_app')
       AND rolpassword IS NOT NULL"
}

restore_role_passwords() {
  printf '%s\n' "$ROLE_PASSWORDS_BEFORE" \
    | docker exec -i life-infra-postgres psql -U postgres -d "$DATABASE" -XAq -v ON_ERROR_STOP=1 --single-transaction -f - >/dev/null
}

# The convergence can change a password the live color still logs in with: life's on the
# first deploy that moves the app to life_app, and life_app's on a rotation. So each role's
# verifier is saved first, and a deploy that fails before the switch puts them back.
converge_database_roles() {
  FAILURE_STEP="database_roles"
  log_info "database_roles_started" | tee -a "$LOG_FILE"
  cd "$INSTALL_DIR"

  if ! ROLE_PASSWORDS_BEFORE=$(save_role_passwords); then
    FAILURE_OUTPUT="Could not read the roles' password verifiers before converging them"
    log_error "role_passwords_save_failed" | tee -a "$LOG_FILE"
    exit 1
  fi

  local roles_output
  if roles_output=$(scripts/converge-database-roles.sh 2>&1); then
    ROLES_CONVERGED=true
    log_info "database_roles_completed" | tee -a "$LOG_FILE"
  else
    FAILURE_OUTPUT="$roles_output"
    log_error "database_roles_failed" "output" "$roles_output" | tee -a "$LOG_FILE"
    exit 1
  fi
}

# The migrations log in as the database's owner, named for the database, whose
# password the serving containers never hold. It reaches this one command's
# environment.
run_migrations() {
  FAILURE_STEP="migrations"
  log_info "migrations_started" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
  cd "$INSTALL_DIR"

  local migration_output
  if migration_output=$(sops exec-env secrets/secrets.postgres-roles.prod.enc.env \
    "docker exec -w /app/life -e POSTGRES_OWNER_PASSWORD life-${DEPLOY_COLOR}-api sh -c 'POSTGRES_USERNAME=\"\$POSTGRES_DB\" POSTGRES_PASSWORD=\"\$POSTGRES_OWNER_PASSWORD\" exec alembic upgrade head'" 2>&1); then
    log_info "migrations_completed" "color" "$DEPLOY_COLOR" "output" "$migration_output" | tee -a "$LOG_FILE"
  else
    FAILURE_OUTPUT="$migration_output"
    log_error "migrations_failed" "color" "$DEPLOY_COLOR" "output" "$migration_output" | tee -a "$LOG_FILE"
    exit 1
  fi
}

run_smoke_tests() {
  FAILURE_STEP="smoke_tests"
  log_info "smoke_tests_started" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"

  # The web container serves the page, and reaches this color's API through
  # its proxy, which every API request from the browser takes.
  local web_output
  if ! web_output=$(docker exec "life-${DEPLOY_COLOR}-web" wget -qO- http://127.0.0.1:8080/ 2>&1); then
    FAILURE_OUTPUT="The web container is not serving the page: $web_output"
    log_error "web_smoke_failed" "color" "$DEPLOY_COLOR" "output" "${web_output:0:200}" | tee -a "$LOG_FILE"
    exit 1
  fi
  if ! web_output=$(docker exec "life-${DEPLOY_COLOR}-web" wget -qO- http://127.0.0.1:8080/health 2>&1); then
    FAILURE_OUTPUT="The web container does not reach the API: $web_output"
    log_error "web_proxy_smoke_failed" "color" "$DEPLOY_COLOR" "output" "${web_output:0:200}" | tee -a "$LOG_FILE"
    exit 1
  fi
  log_info "web_smoke_passed" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"

  # Run the full smoke test suite via the API's built-in endpoint
  # Use -s (silent) but NOT -f so we get the response body on errors
  local admin_email
  admin_email=$(grep '^USERS_DEFAULT_ADMIN_USER_EMAIL=' "$INSTALL_DIR/.env" | cut -d= -f2- | tr -d '"')
  if [[ -z "$admin_email" ]]; then
    FAILURE_OUTPUT="USERS_DEFAULT_ADMIN_USER_EMAIL not found in .env"
    log_error "smoke_admin_email_missing" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
    exit 1
  fi
  log_info "smoke_using_admin" "email" "$admin_email" | tee -a "$LOG_FILE"

  local smoke_output http_code
  smoke_output=$(docker exec "life-${DEPLOY_COLOR}-api" curl -s -w '\n%{http_code}' \
    -X POST http://localhost:8000/api/v1/admin/smoke-tests \
    -H "Remote-User: ${admin_email}" \
    -H "Remote-Email: ${admin_email}" 2>&1)
  local curl_exit=$?

  # Split response body from HTTP status code (appended by -w)
  http_code=$(echo "$smoke_output" | tail -1)
  smoke_output=$(echo "$smoke_output" | sed '$d')

  if [[ $curl_exit -ne 0 ]]; then
    FAILURE_OUTPUT="curl failed (exit $curl_exit): $smoke_output"
    log_error "smoke_curl_failed" "color" "$DEPLOY_COLOR" "exit" "$curl_exit" "output" "${smoke_output:0:300}" | tee -a "$LOG_FILE"
    exit 1
  fi

  if [[ "$http_code" != "200" ]]; then
    FAILURE_OUTPUT="Smoke endpoint HTTP $http_code: ${smoke_output:0:500}"
    log_error "smoke_http_error" "color" "$DEPLOY_COLOR" "http_code" "$http_code" "body" "${smoke_output:0:300}" | tee -a "$LOG_FILE"
    exit 1
  fi

  # Verify all critical endpoints passed
  if ! echo "$smoke_output" | jq -e '.all_passed == true' >/dev/null 2>&1; then
    local failed_endpoints
    failed_endpoints=$(echo "$smoke_output" | jq -r '.results[] | select(.passed == false) | "\(.path) (\(.status_code // .error))"' 2>/dev/null || echo "unknown")
    FAILURE_OUTPUT="Critical smoke tests failed: $failed_endpoints"
    log_error "smoke_tests_failed" "color" "$DEPLOY_COLOR" "failed" "$failed_endpoints" | tee -a "$LOG_FILE"
    exit 1
  fi

  local passed total
  passed=$(echo "$smoke_output" | jq -r '.passed' 2>/dev/null || echo "?")
  total=$(echo "$smoke_output" | jq -r '.total' 2>/dev/null || echo "?")
  log_info "smoke_tests_passed" "color" "$DEPLOY_COLOR" "passed" "$passed" "total" "$total" | tee -a "$LOG_FILE"

  log_info "all_smoke_tests_passed" "color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
}

generate_services_file() {
  # Generate services.yml pointing to the given color.
  # The YAML itself is written by scripts/generate-services-yml.sh, which the
  # CLI's rollback path also calls.
  local color="$1"
  local services_file="${INSTALL_DIR}/deploy-containers/traefik/dynamic/prod/services.yml"

  "${INSTALL_DIR}/scripts/generate-services-yml.sh" "$color" "$services_file" 'deploy script'
}

switch_traffic() {
  FAILURE_STEP="switch_traffic"
  log_info "traffic_switch_started" \
    "from" "${LIVE_COLOR:-none}" \
    "to" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"

  generate_services_file "$DEPLOY_COLOR"

  log_info "traffic_switched" "active_color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
}

update_state() {
  echo "$DEPLOY_COLOR" >"$STATE_FILE"
  log_info "state_updated" "active_color" "$DEPLOY_COLOR" | tee -a "$LOG_FILE"
}

stop_old_containers() {
  if [[ -z "$LIVE_COLOR" ]]; then
    log_info "no_old_containers" "reason" "first_deploy" | tee -a "$LOG_FILE"
    return 0
  fi

  log_info "grace_period_started" "seconds" "$GRACE_PERIOD" "old_color" "$LIVE_COLOR" | tee -a "$LOG_FILE"
  sleep "$GRACE_PERIOD"

  log_info "stopping_old_containers" "color" "$LIVE_COLOR" | tee -a "$LOG_FILE"
  compose_app_down "$LIVE_COLOR" 2>&1 | tee -a "$LOG_FILE" || true

  log_info "old_containers_stopped" "color" "$LIVE_COLOR" | tee -a "$LOG_FILE"
}

cleanup_docker() {
  # Removes every image no container uses, the old color's included. An image
  # pulled by digest alone is not dangling on Docker's containerd image store,
  # so a plain prune would keep every release the host ever ran. The host runs
  # only this app, and the live color and the infrastructure hold theirs.
  # Images are built in GitHub Actions, so the host holds no build cache.
  # The host is an unprivileged container, which may not trim its own
  # filesystem. The hypervisor trims it instead.
  log_info "docker_cleanup_started" | tee -a "$LOG_FILE"
  docker image prune --all --force 2>&1 | tail -1 | tee -a "$LOG_FILE" || true
  log_info "docker_cleanup_completed" | tee -a "$LOG_FILE"
}

main() {
  DEPLOY_STARTED=true
  DEPLOY_START_TIME=$(date +%s)
  log_info "deployment_started" "install_dir" "$INSTALL_DIR" "version" "$VERSION" "revision" "$REVISION" | tee -a "$LOG_FILE"

  acquire_lock
  check_prerequisites
  decrypt_secrets

  # Source Slack webhook URL and the database's name from decrypted .env
  if [[ -f "$INSTALL_DIR/.env" ]]; then
    SLACK_WEBHOOK_URL=$(grep '^SLACK_WEBHOOK_URL=' "$INSTALL_DIR/.env" | cut -d= -f2- | tr -d '"')
    export SLACK_WEBHOOK_URL
    DATABASE=$(grep '^POSTGRES_DB=' "$INSTALL_DIR/.env" | cut -d= -f2- | tr -d '"')
  fi

  determine_colors
  ensure_infra_running
  converge_database_roles
  pull_new_images
  start_new_containers
  wait_for_healthy
  run_migrations
  run_smoke_tests

  # === POINT OF NO RETURN ===
  # Everything above verified successfully. Now switch traffic.
  switch_traffic
  update_state
  stop_old_containers
  cleanup_docker

  DEPLOY_SUCCESS=true

  local end_time duration_secs duration_str
  end_time=$(date +%s)
  duration_secs=$((end_time - DEPLOY_START_TIME))
  duration_str="$((duration_secs / 60))m $((duration_secs % 60))s"

  log_info "deployment_completed" \
    "version" "$VERSION" \
    "revision" "$REVISION" \
    "color" "$DEPLOY_COLOR" \
    "duration_seconds" "$duration_secs" | tee -a "$LOG_FILE"

  local message="*Version:* \`${VERSION}\`"
  message+="\n*Commit:* \`${REVISION}\`"
  message+="\n*Duration:* ${duration_str}"
  message+="\n*Active Color:* ${DEPLOY_COLOR}"
  message+="\n*URL:* https://ichrisbirch.com"

  notify_slack "success" "$message"
}

main "$@"
