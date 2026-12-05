#!/usr/bin/env bash
# Run targets for this repo and for a service written by scripts/new-service.sh.
# Non-trivial shell lives here so it can run under macOS bash 3.2.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
if [[ -f $root/kit/go.mod ]]; then
  service_dir=$root/service
else
  service_dir=$root
fi

cd "$root"

work=
api_pid=
worker_pid=
started_docker=0

usage() {
  cat <<'EOF'
help                 List targets
env                  Create .env from .env.example with random secrets (mode 600; never overwrite or print them)
db-up                Start docker compose MySQL and wait until it accepts connections
db-down              Stop the docker compose MySQL
migrate              Apply database migrations
run                  Run the HTTP API in the foreground (cmd/api)
run-worker           Run the outbox worker in the foreground (cmd/worker)
token                Print a demo JWT (cmd/minttoken)
rates                Call the public rate APIs with no database
call                 Run examples/callapi against an API that is already running
cmd                  Load .env and run a package in the service module: make cmd CMD=./cmd/hello
demo                 One command from a fresh clone: env, MySQL, migrate, API, worker, example, then stop
fmt                  Format Go files
fmt-check            Fail if gofmt would change a file
vet                  Run go vet
test                 Run the unit tests
test-race            Run the unit tests with the race detector
test-integration     Run integration tests; requires MYSQL_TEST_DSN
test-live            Call the real public rate APIs from the marketrate tests
lint                 Run golangci-lint
vuln                 Run govulncheck
build                Compile every package
EOF
}

die() {
  printf '%s\n' "$1" >&2
  exit 1
}

require_python() {
  command -v python3 >/dev/null 2>&1 || die "python3 is required"
}

have_docker() {
  command -v docker >/dev/null 2>&1 || return 1
  docker compose version >/dev/null 2>&1
}

require_docker() {
  have_docker || die "docker compose is not available. Install Docker, or set MYSQL_DSN and do not use this target."
}

require_env_file() {
  [[ -f $root/.env ]] || die "No .env file. Run: make env"
}

trim() {
  local value=$1
  value=${value#"${value%%[![:space:]]*}"}
  value=${value%"${value##*[![:space:]]}"}
  printf '%s' "$value"
}

strip_quotes() {
  local value=$1 first last
  if [[ ${#value} -ge 2 ]]; then
    first=${value:0:1}
    last=${value:$((${#value} - 1)):1}
    if [[ $first == "$last" && ( $first == "'" || $first == '"' ) ]]; then
      value=${value:1:${#value}-2}
    fi
  fi
  printf '%s' "$value"
}

# Export assignments from .env. A variable already set in the environment wins,
# including when that value is empty.
load_dotenv() {
  local file=$root/.env line key value
  [[ -f $file ]] || return 0
  while IFS= read -r line || [[ -n $line ]]; do
    line=$(trim "$line")
    case $line in
      ''|\#*) continue ;;
    esac
    if [[ $line == export\ * ]]; then
      line=$(trim "${line#export }")
    fi
    case $line in
      [A-Za-z_]*=*) ;;
      *) continue ;;
    esac
    key=${line%%=*}
    value=$(strip_quotes "${line#*=}")
    if [[ -n ${!key+x} ]]; then
      continue
    fi
    export "$key=$value"
  done <"$file"
}

cmd_env() {
  local dest=$root/.env
  if [[ -e $dest ]]; then
    printf '%s\n' ".env already exists; leaving it unchanged" >&2
    return 0
  fi
  require_python
  [[ -f $root/.env.example ]] || die "missing .env.example"
  python3 - "$root/.env.example" "$dest" <<'PY'
import os
import secrets
import sys

src, dest = sys.argv[1], sys.argv[2]
replacements = {
    "JWT_HMAC_SECRET": secrets.token_hex(32),
    "API_KEY_SECRET": secrets.token_hex(32),
    "WEBHOOK_SECRET": secrets.token_hex(32),
    "API_KEY_ID": "demo-key",
    "API_KEY_OWNER": "demo-owner",
    "WEBHOOK_KEY_ID": "demo-webhook",
}
lines = []
with open(src, encoding="utf-8") as handle:
    for raw in handle.read().splitlines():
        stripped = raw.strip()
        if not stripped or stripped.startswith("#") or "=" not in stripped:
            lines.append(raw)
            continue
        body = stripped[7:].strip() if stripped.startswith("export ") else stripped
        key, _, _value = body.partition("=")
        key = key.strip()
        if key in replacements:
            lines.append("%s=%s" % (key, replacements.pop(key)))
        else:
            lines.append(raw)
if replacements:
    sys.stderr.write("missing keys in .env.example: %s\n" % ", ".join(sorted(replacements)))
    sys.exit(1)
flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL
try:
    fd = os.open(dest, flags, 0o600)
except FileExistsError:
    sys.stderr.write(".env already exists; leaving it unchanged\n")
    sys.exit(0)
with os.fdopen(fd, "w", encoding="utf-8") as handle:
    handle.write("\n".join(lines) + "\n")
os.chmod(dest, 0o600)
PY
  printf '%s\n' "wrote .env" >&2
}

cmd_db_up() {
  local i
  require_docker
  docker compose up -d mysql
  i=0
  while [[ $i -lt 60 ]]; do
    if docker compose exec -T mysql mysql --protocol=TCP -h 127.0.0.1 -uroot -e 'SELECT 1' >/dev/null 2>&1; then
      printf '%s\n' "mysql is accepting connections" >&2
      return 0
    fi
    i=$((i + 1))
    sleep 2
  done
  die "mysql did not accept connections within 120s"
}

cmd_db_down() {
  require_docker
  docker compose down
}

cmd_migrate() {
  require_env_file
  load_dotenv
  (cd "$service_dir" && go run ./cmd/migrate)
}

cmd_run() {
  require_env_file
  load_dotenv
  cd "$service_dir"
  exec go run ./cmd/api
}

cmd_run_worker() {
  require_env_file
  load_dotenv
  cd "$service_dir"
  exec go run ./cmd/worker
}

cmd_token() {
  require_env_file
  load_dotenv
  (cd "$service_dir" && go run ./cmd/minttoken)
}

cmd_rates() {
  load_dotenv
  (cd "$service_dir" && go run ./examples/publicrates)
}

http_host_port() {
  local addr=${HTTP_ADDRESS:-:8080} host port
  case $addr in
    :*)
      host=127.0.0.1
      port=${addr#:}
      ;;
    *)
      host=${addr%:*}
      port=${addr##*:}
      ;;
  esac
  case $host in
    ''|0.0.0.0|'[::]'|::) host=127.0.0.1 ;;
  esac
  printf '%s %s\n' "$host" "$port"
}

port_in_use() {
  local host=$1 port=$2
  require_python
  python3 - "$host" "$port" <<'PY'
import socket
import sys

host, port = sys.argv[1], int(sys.argv[2])
sock = socket.socket()
sock.settimeout(0.5)
try:
    sock.connect((host, port))
except OSError:
    sys.exit(1)
else:
    sys.exit(0)
finally:
    sock.close()
PY
}

new_idempotency_key() {
  require_python
  python3 -c 'import secrets; print("demo-" + secrets.token_hex(8))'
}

check_example_status() {
  require_python
  printf '%s\n' "$1" | python3 -c '
import sys
expected = [
    ("create", "201"),
    ("replay", "201"),
    ("get", "200"),
    ("cancel", "200"),
    ("board", "200"),
    ("webhook", "202"),
]
seen = {}
for line in sys.stdin:
    parts = line.split()
    if len(parts) >= 2 and parts[0] in dict(expected):
        seen[parts[0]] = parts[1]
bad = False
for label, want in expected:
    got = seen.get(label)
    if got != want:
        bad = True
        sys.stderr.write("example %s: got %s, want %s\n" % (label, got or "no line", want))
if bad:
    sys.exit(1)
'
}

order_id_from_example() {
  require_python
  printf '%s\n' "$1" | python3 -c '
import json
import sys
for line in sys.stdin:
    if not line.startswith("create "):
        continue
    body = line.split(" ", 2)[2]
    print(json.loads(body)["id"])
    raise SystemExit(0)
sys.stderr.write("example create response has no order id\n")
raise SystemExit(1)
'
}

# user[:password]@tcp(host:port)/database. The password may contain ':' or '@'.
# The last '@tcp(' ends the user info.
parse_dsn() {
  local dsn=$1 userinfo after suffix hostport dbpart
  after=${dsn##*@tcp(}
  suffix="@tcp(${after}"
  userinfo=${dsn%"$suffix"}
  if [[ $userinfo == *:* ]]; then
    dsn_user=${userinfo%%:*}
    dsn_pass=${userinfo#*:}
  else
    dsn_user=$userinfo
    dsn_pass=
  fi
  hostport=${after%%)*}
  dsn_host=${hostport%%:*}
  dsn_port=${hostport##*:}
  dbpart=${after#*)/}
  dsn_db=${dbpart%%\?*}
  if [[ -z $dsn_user || -z $dsn_host || -z $dsn_port || -z $dsn_db || $dsn != *@tcp\(*\)/* ]]; then
    die "cannot parse MYSQL_DSN; expected user[:password]@tcp(host:port)/database"
  fi
}

find_mysql_client() {
  local candidate
  if [[ -n ${MYSQL_CLIENT:-} ]]; then
    [[ -x $MYSQL_CLIENT ]] || die "MYSQL_CLIENT is not executable"
    printf '%s\n' "$MYSQL_CLIENT"
    return 0
  fi
  if command -v mysql >/dev/null 2>&1; then
    command -v mysql
    return 0
  fi
  for candidate in \
    /opt/homebrew/bin/mysql \
    /opt/homebrew/opt/mysql/bin/mysql \
    /opt/homebrew/opt/mysql@8.4/bin/mysql \
    /usr/local/bin/mysql \
    /usr/bin/mysql
  do
    if [[ -x $candidate ]]; then
      printf '%s\n' "$candidate"
      return 0
    fi
  done
  die "mysql client not found. Install it or set MYSQL_CLIENT. demo uses docker compose exec only when it started MySQL itself."
}

# MYSQL_PWD keeps the password out of argv. -p would show it in ps.
query_mysql() {
  local sql=$1 client status errfile message
  parse_dsn "$MYSQL_DSN"
  errfile=$(mktemp "${TMPDIR:-/tmp}/orders-mysql.XXXXXX")
  status=0
  if [[ $started_docker -eq 1 ]]; then
    if [[ -n $dsn_pass ]]; then
      MYSQL_PWD="$dsn_pass" docker compose exec -T -e MYSQL_PWD mysql \
        mysql --protocol=TCP --connect-timeout=5 --batch --skip-column-names --silent \
        -h 127.0.0.1 -u "$dsn_user" "$dsn_db" -e "$sql" 2>"$errfile" || status=$?
    else
      docker compose exec -T mysql mysql --protocol=TCP --connect-timeout=5 --batch --skip-column-names --silent \
        -h 127.0.0.1 -u "$dsn_user" "$dsn_db" -e "$sql" 2>"$errfile" || status=$?
    fi
  else
    client=$(find_mysql_client) || return $?
    if [[ -n $dsn_pass ]]; then
      MYSQL_PWD="$dsn_pass" "$client" --protocol=TCP --connect-timeout=5 --batch --skip-column-names --silent \
        -h "$dsn_host" -P "$dsn_port" -u "$dsn_user" "$dsn_db" -e "$sql" 2>"$errfile" || status=$?
    else
      "$client" --protocol=TCP --connect-timeout=5 --batch --skip-column-names --silent \
        -h "$dsn_host" -P "$dsn_port" -u "$dsn_user" "$dsn_db" -e "$sql" 2>"$errfile" || status=$?
    fi
  fi
  if [[ $status -ne 0 ]]; then
    message=$(trim "$(tr '\n' ' ' <"$errfile")")
    rm -f "$errfile"
    if [[ -z $message ]]; then
      message="exit ${status}"
    fi
    printf '%s\n' "mysql query failed: ${message}" >&2
    return "$status"
  fi
  rm -f "$errfile"
}

process_alive() {
  local pid=$1 state
  [[ -n $pid ]] || return 1
  state=$(ps -p "$pid" -o state= 2>/dev/null || true)
  state=${state// /}
  [[ -n $state && ${state:0:1} != Z ]]
}

stop_pid() {
  local pid=$1 i
  [[ -n $pid ]] || return 0
  if process_alive "$pid"; then
    kill "$pid" 2>/dev/null || true
    i=0
    while process_alive "$pid" && [[ $i -lt 150 ]]; do
      sleep 0.2
      i=$((i + 1))
    done
    if process_alive "$pid"; then
      kill -9 "$pid" 2>/dev/null || true
    fi
  fi
  wait "$pid" 2>/dev/null || true
}

dump_logs() {
  printf '%s\n' "--- api log ---" >&2
  if [[ -n $work && -f $work/api.log ]]; then
    cat "$work/api.log" >&2 || true
  fi
  printf '%s\n' "--- worker log ---" >&2
  if [[ -n $work && -f $work/worker.log ]]; then
    cat "$work/worker.log" >&2 || true
  fi
}

cleanup() {
  local status=$?
  trap - EXIT INT TERM
  if [[ -n $api_pid || -n $worker_pid ]]; then
    printf '%s\n' "stopping api and worker" >&2
  fi
  stop_pid "$api_pid"
  stop_pid "$worker_pid"
  if [[ -n $work && -d $work ]]; then
    rm -rf "$work"
  fi
  exit "$status"
}

print_no_database() {
  cat >&2 <<'EOF'
No MYSQL_DSN in the environment, and docker is not available.
make demo starts MySQL with docker compose only when MYSQL_DSN is unset.
Install Docker and run make demo again, or start MySQL 8.4 yourself and pass the DSN:

  MYSQL_DSN='root:@tcp(127.0.0.1:3306)/app?parseTime=true&charset=utf8mb4&loc=UTC' make demo

The DSN must include parseTime=true. Leave multiStatements and clientFoundRows disabled.
A MYSQL_DSN that is set only inside .env does not count; export it to skip Docker.
EOF
}

wait_ready() {
  local host=$1 port=$2 i
  i=0
  while [[ $i -lt 60 ]]; do
    if ! process_alive "$api_pid"; then
      wait "$api_pid" 2>/dev/null || true
      api_pid=
      printf '%s\n' "api process exited before /readyz" >&2
      return 1
    fi
    if curl -fsS --max-time 2 "http://${host}:${port}/readyz" >/dev/null 2>&1; then
      return 0
    fi
    i=$((i + 1))
    sleep 0.5
  done
  printf '%s\n' "timed out waiting for http://${host}:${port}/readyz" >&2
  return 1
}

wait_projections() {
  local id=$1 i rows line created cancelled
  printf '%s\n' "waiting for the worker to consume events for order ${id}" >&2
  i=0
  while [[ $i -lt 30 ]]; do
    if ! process_alive "$worker_pid"; then
      printf '%s\n' "worker exited before consuming events" >&2
      return 1
    fi
    if ! rows=$(query_mysql "SELECT event_type FROM order_projections WHERE order_id='${id}' ORDER BY event_type"); then
      exit 1
    fi
    created=0
    cancelled=0
    while IFS= read -r line; do
      line=${line%$'\r'}
      case $line in
        order.created) created=1 ;;
        order.cancelled) cancelled=1 ;;
      esac
    done <<<"$rows"
    if [[ $created -eq 1 && $cancelled -eq 1 ]]; then
      printf '%s\n' "worker consumed order.created and order.cancelled for ${id}"
      printf '%s\n' "$rows"
      return 0
    fi
    i=$((i + 1))
    sleep 1
  done
  printf '%s\n' "timed out waiting for order.created and order.cancelled for ${id}" >&2
  printf '%s\n' "$rows" >&2
  return 1
}

cmd_go() {
  [[ $# -ge 1 ]] || die "usage: make cmd CMD=./cmd/hello"
  require_env_file
  load_dotenv
  cd "$service_dir"
  exec go run "$@"
}

cmd_call() {
  local host port key output token call_status
  require_env_file
  load_dotenv
  read -r host port <<<"$(http_host_port)"
  if [[ -n ${IDEMPOTENCY_KEY:-} ]]; then
    key=$IDEMPOTENCY_KEY
  else
    key=$(new_idempotency_key)
  fi
  printf '%s\n' "idempotency key: ${key}" >&2
  token=$(cd "$service_dir" && go run ./cmd/minttoken)
  set +e
  output=$(
    cd "$service_dir" &&
      API_URL="http://${host}:${port}" \
        TOKEN="$token" \
        API_KEY="${API_KEY_ID}.${API_KEY_SECRET}" \
        IDEMPOTENCY_KEY="$key" \
        go run ./examples/callapi
  )
  call_status=$?
  set -e
  printf '%s\n' "$output"
  [[ $call_status -eq 0 ]] || exit "$call_status"
  check_example_status "$output"
}

cmd_demo() {
  local caller_mysql=0 host port key output id call_status
  if [[ -n ${MYSQL_DSN:-} ]]; then
    caller_mysql=1
  fi
  if [[ ! -e $root/.env ]]; then
    cmd_env
  fi
  load_dotenv
  started_docker=0
  if [[ $caller_mysql -eq 0 ]]; then
    if have_docker; then
      cmd_db_up
      started_docker=1
    else
      print_no_database
      exit 1
    fi
  else
    printf '%s\n' "using the MYSQL_DSN already set in the environment" >&2
    find_mysql_client >/dev/null
  fi
  [[ -n ${MYSQL_DSN:-} ]] || die "MYSQL_DSN is empty"
  cmd_migrate
  read -r host port <<<"$(http_host_port)"
  [[ $port =~ ^[0-9]+$ ]] || die "cannot parse port from HTTP_ADDRESS=${HTTP_ADDRESS:-:8080}"
  if port_in_use "$host" "$port"; then
    die "port ${host}:${port} is already in use (HTTP_ADDRESS=${HTTP_ADDRESS:-:8080}). Stop that process or set HTTP_ADDRESS to a free port. demo will not send it any requests."
  fi
  work=$(mktemp -d "${TMPDIR:-/tmp}/orders-demo.XXXXXX")
  api_pid=
  worker_pid=
  trap cleanup EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  printf '%s\n' "building api and worker" >&2
  (cd "$service_dir" && go build -o "$work/api" ./cmd/api)
  (cd "$service_dir" && go build -o "$work/worker" ./cmd/worker)
  "$work/api" >"$work/api.log" 2>&1 &
  api_pid=$!
  "$work/worker" >"$work/worker.log" 2>&1 &
  worker_pid=$!
  if ! wait_ready "$host" "$port"; then
    dump_logs
    exit 1
  fi
  key=$(new_idempotency_key)
  printf '%s\n' "idempotency key: ${key}" >&2
  set +e
  output=$(
    cd "$service_dir" &&
      API_URL="http://${host}:${port}" \
        TOKEN="$(go run ./cmd/minttoken)" \
        API_KEY="${API_KEY_ID}.${API_KEY_SECRET}" \
        IDEMPOTENCY_KEY="$key" \
        go run ./examples/callapi
  )
  call_status=$?
  set -e
  printf '%s\n' "$output"
  if [[ $call_status -ne 0 ]]; then
    dump_logs
    exit "$call_status"
  fi
  if ! check_example_status "$output"; then
    dump_logs
    exit 1
  fi
  id=$(order_id_from_example "$output")
  [[ $id =~ ^[0-9a-fA-F-]{36}$ ]] || die "refusing to query projections for an unexpected order id"
  if ! wait_projections "$id"; then
    dump_logs
    exit 1
  fi
}

main() {
  case ${1:-help} in
    help) usage ;;
    env) cmd_env ;;
    db-up) cmd_db_up ;;
    db-down) cmd_db_down ;;
    migrate) cmd_migrate ;;
    run) cmd_run ;;
    run-worker) cmd_run_worker ;;
    token) cmd_token ;;
    rates) cmd_rates ;;
    call) cmd_call ;;
    cmd)
      shift
      cmd_go "$@"
      ;;
    demo) cmd_demo ;;
    *)
      printf '%s\n' "unknown target: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
}

main "$@"
