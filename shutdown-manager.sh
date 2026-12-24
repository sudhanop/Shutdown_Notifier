#!/usr/bin/env bash
set -Eeuo pipefail

APP_NAME="eb-notifier"
DEFAULT_PORT=1212
DEFAULT_VPS_IP="laxmi-prod"
DEFAULT_VPS_PORT=22
DEFAULT_VPS_USER="sysInfra"
DEFAULT_SSH_KEY="/home/sudhan_dev/.ssh/laxmi/id_rsa_laxmi_sysinfra"
DEFAULT_DEPLOY_MODE="docker"
DEFAULT_REMOTE_BASE="/apps/shutdown"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="${ROOT_DIR}/.env"
PORT="$DEFAULT_PORT"

BOLD=$'\033[1m'
DIM=$'\033[2m'
RED=$'\033[31m'
GREEN=$'\033[32m'
YELLOW=$'\033[33m'
CYAN=$'\033[36m'
MAGENTA=$'\033[35m'
NC=$'\033[0m'

die() {
    printf '%sError:%s %s\n' "$RED" "$NC" "$*" >&2
    exit 1
}

banner() {
    printf '\n%s%sEB SHUTDOWN NOTIFIER%s\n' "$BOLD" "$CYAN" "$NC"
    printf '%sVPS deployment · Docker or native Linux · no domain required%s\n\n' "$DIM" "$NC"
}

show_help() {
    cat <<EOF
EB Shutdown Notifier — deployment manager

Usage: $0 [COMMAND] [OPTIONS]

Commands:
  deploy                 Interactive VPS deployment (Docker or native/systemd)
  build                  Build the UI and Linux amd64 binary
  start | stop           Start or stop the local app
  restart | status       Restart or show local app status
  logs [lines]           Show local app logs
  follow-logs            Follow local app logs
  once                   Run a single check now
  test-email             Send a test email from the local app
  vps-test-email         Send a confirmed test email from the deployed VPS app
  docker-compose-up      Build and start locally with Docker Compose
  docker-compose-down    Stop the local Docker Compose app (keeps data)
  help                   Show this help

Options:
  --port PORT            Local/deployment browser port (default: ${DEFAULT_PORT})
  --env PATH             Environment file (default: .env)

VPS deployment starts with the configured host/user/SSH-key/install-path
defaults, all of which can be changed at the prompts. If the key is unavailable,
SSH can authenticate through your agent or prompt for the server password.
It does not use or change other projects' domains or ports.
The web app listens on all network interfaces; allow the selected TCP port in
the VPS/cloud firewall to reach it from your browser.
EOF
}

valid_port() {
    [[ "$1" =~ ^[0-9]{1,5}$ ]] && (( 10#$1 >= 1024 && 10#$1 <= 65535 ))
}

prompt_value() {
    local __resultvar="$1" prompt="$2" default="${3:-}" answer
    if [[ -n "$default" ]]; then
        read -r -p "$(printf '%s%s%s [%s]: ' "$CYAN" "$prompt" "$NC" "$default")" answer
        answer="${answer:-$default}"
    else
        read -r -p "$(printf '%s%s%s: ' "$CYAN" "$prompt" "$NC")" answer
    fi
    printf -v "$__resultvar" '%s' "$answer"
}

confirm() {
    local answer default="${2:-no}" suffix='[y/N]'
    [[ "$default" == yes ]] && suffix='[Y/n]'
    read -r -p "$(printf '%s%s%s %s: ' "$YELLOW" "$1" "$NC" "$suffix")" answer
    if [[ -z "$answer" ]]; then
        [[ "$default" == yes ]]
    else
        [[ "$answer" =~ ^[Yy]([Ee][Ss])?$ ]]
    fi
}

build_ui() {
    [[ -f "${ROOT_DIR}/ui/package-lock.json" ]] || die "ui/package-lock.json is missing"
    printf '%s→ Building React UI...%s\n' "$CYAN" "$NC"
    (cd "${ROOT_DIR}/ui" && npm ci --no-audit --no-fund && npm run build)
}

cmd_build() {
    build_ui
    printf '%s→ Building Linux amd64 backend...%s\n' "$CYAN" "$NC"
    (cd "$ROOT_DIR" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
        go build -trimpath -ldflags="-s -w -X main.version=3.0.0 -X main.buildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
        -o "${ROOT_DIR}/${APP_NAME}" ./cmd/server)
    printf '%sBuild complete: %s%s\n' "$GREEN" "${ROOT_DIR}/${APP_NAME}" "$NC"
}

ensure_env() {
    local missing=0
    if [[ ! -f "$ENV_FILE" ]]; then
        printf '%sMissing environment file: %s%s\n' "$RED" "$ENV_FILE" "$NC" >&2
        printf 'Create it from the safe template: cp .env.example %q\n' "$ENV_FILE" >&2
        printf 'Then set SMTP_PASS and NOTIFY_RECIPIENTS in that file.\n' >&2
        missing=1
    fi
    if [[ ! -f "${ROOT_DIR}/config.json" ]]; then
        printf '%sMissing config.json%s\n' "$RED" "$NC" >&2
        printf 'Create it from the safe template: cp config.example.json config.json\n' >&2
        printf 'Edit config.json with your watched locations and SMTP sender settings.\n' >&2
        missing=1
    fi
    if (( missing )); then
        die "Create the missing configuration file(s), then run the command again."
    fi
}

local_health_check() {
    if command -v curl >/dev/null 2>&1; then
        curl -fsS --max-time 2 "http://127.0.0.1:${PORT}/api/health" >/dev/null
    else
        (exec 3<>"/dev/tcp/127.0.0.1/${PORT}") >/dev/null 2>&1
    fi
}

cmd_start() {
    ensure_env
    [[ -x "${ROOT_DIR}/${APP_NAME}" ]] || die "Binary/UI missing. Run '$0 build' first."
    cd "$ROOT_DIR"
    mkdir -p "${ROOT_DIR}/data"
    local pid_file="${ROOT_DIR}/data/${APP_NAME}.pid"
    if [[ -f "$pid_file" ]]; then
        local existing_pid existing_command
        existing_pid="$(<"$pid_file")"
        existing_command=''
        [[ "$existing_pid" =~ ^[0-9]+$ && -r "/proc/$existing_pid/cmdline" ]] &&
            existing_command="$(tr '\0' ' ' <"/proc/$existing_pid/cmdline")"
        if [[ "$existing_command" == "${ROOT_DIR}/${APP_NAME} "* ]] &&
           kill -0 "$existing_pid" 2>/dev/null; then
            printf '%sAlready running (PID %s).%s\n' "$YELLOW" "$existing_pid" "$NC"
            return
        fi
        rm -f "$pid_file"
    fi
    rm -f "$pid_file"
    nohup "${ROOT_DIR}/${APP_NAME}" --port "$PORT" --env "$ENV_FILE" \
        --ui-dir "${ROOT_DIR}/ui/dist" >>"${ROOT_DIR}/data/notifier.log" 2>&1 &
    local pid=$!
    printf '%s\n' "$pid" >"$pid_file"
    sleep 2
    if kill -0 "$pid" 2>/dev/null && local_health_check; then
        printf '%sRunning: http://localhost:%s/ (PID %s)%s\n' "$GREEN" "$PORT" "$pid" "$NC"
    else
        rm -f "$pid_file"
        printf '%sStartup failed. Recent log output:%s\n' "$RED" "$NC" >&2
        tail -n 30 "${ROOT_DIR}/data/notifier.log" >&2 || true
        return 1
    fi
}

cmd_stop() {
    local pid_file="${ROOT_DIR}/data/${APP_NAME}.pid"
    if [[ ! -f "$pid_file" ]]; then
        printf '%sNo local PID file; nothing to stop.%s\n' "$YELLOW" "$NC"
        return
    fi
    local pid
    pid="$(<"$pid_file")"
    [[ "$pid" =~ ^[0-9]+$ ]] || die "Invalid PID file: $pid_file"
    if kill -0 "$pid" 2>/dev/null; then
        local process_command=''
        [[ -r "/proc/$pid/cmdline" ]] && process_command="$(tr '\0' ' ' <"/proc/$pid/cmdline")"
        [[ "$process_command" == "${ROOT_DIR}/${APP_NAME} "* ]] ||
            die "PID $pid is not the notifier; refusing to stop an unrelated process."
        kill "$pid"
        for _ in {1..20}; do
            kill -0 "$pid" 2>/dev/null || break
            sleep 1
        done
        kill -0 "$pid" 2>/dev/null &&
            die "Notifier PID $pid did not stop; PID file has been retained."
    fi
    rm -f "$pid_file"
    printf '%sLocal app stopped.%s\n' "$GREEN" "$NC"
}

cmd_restart() {
    cmd_stop
    cmd_start
}

cmd_status() {
    local pid_file="${ROOT_DIR}/data/${APP_NAME}.pid"
    if [[ -f "$pid_file" ]] && kill -0 "$(<"$pid_file")" 2>/dev/null; then
        printf '%sRunning%s (PID %s), port %s\n' "$GREEN" "$NC" "$(<"$pid_file")" "$PORT"
        printf 'URL: http://localhost:%s/\n' "$PORT"
    else
        printf '%sStopped%s\n' "$YELLOW" "$NC"
    fi
}

cmd_once() {
    ensure_env
    [[ -x "${ROOT_DIR}/${APP_NAME}" ]] || die "Run '$0 build' first."
    (cd "$ROOT_DIR" && "./${APP_NAME}" --once --port "$PORT" --env "$ENV_FILE")
}

cmd_test_email() {
    ensure_env
    [[ -x "${ROOT_DIR}/${APP_NAME}" ]] || die "Run '$0 build' first."
    (cd "$ROOT_DIR" && "./${APP_NAME}" --test-email --port "$PORT" --env "$ENV_FILE")
}

cmd_docker_up() {
    ensure_env
    [[ -f "${ROOT_DIR}/docker-compose.yml" ]] || die "docker-compose.yml is missing"
    (cd "$ROOT_DIR" && APP_PORT="$PORT" docker compose up -d --build)
    printf '%sLocal Docker URL: http://localhost:%s/%s\n' "$GREEN" "$PORT" "$NC"
}

cmd_docker_down() {
    (cd "$ROOT_DIR" && docker compose down)
}

ssh_base_options() {
    SSH_OPTIONS=(-o ConnectTimeout=10 -o ServerAliveInterval=30 -o ServerAliveCountMax=3)
    [[ -n "${SSH_KEY:-}" ]] && SSH_OPTIONS+=(-i "$SSH_KEY")
    [[ "$SSH_PORT" != 22 ]] && SSH_OPTIONS+=(-p "$SSH_PORT")
    return 0
}

vps_ssh() {
    ssh "${SSH_OPTIONS[@]}" "$VPS_USER@$VPS_HOST" "$@"
}

vps_scp() {
    local options=(-o ConnectTimeout=10)
    [[ -n "${SSH_KEY:-}" ]] && options+=(-i "$SSH_KEY")
    [[ "$SSH_PORT" != 22 ]] && options+=(-P "$SSH_PORT")
    scp "${options[@]}" "$1" "$VPS_USER@$VPS_HOST:$2"
}

collect_vps_login() {
    prompt_value VPS_HOST "VPS public IP or hostname" "$DEFAULT_VPS_IP"
    [[ "$VPS_HOST" =~ ^[A-Za-z0-9.-]+$ ]] || die "Enter an IP address or hostname (IPv6 is not supported by this prompt)."
    prompt_value VPS_USER "SSH username" "$DEFAULT_VPS_USER"
    [[ "$VPS_USER" =~ ^[A-Za-z_][A-Za-z0-9._-]*$ ]] || die "Invalid SSH username."
    prompt_value SSH_PORT "SSH port ('default' means port 22)" "$DEFAULT_VPS_PORT"
    [[ "$SSH_PORT" == default ]] && SSH_PORT=22
    [[ "$SSH_PORT" =~ ^[0-9]{1,5}$ ]] && (( 10#$SSH_PORT >= 1 && 10#$SSH_PORT <= 65535 )) || die "Invalid SSH port."

    local key_choice
    if [[ -f "$DEFAULT_SSH_KEY" ]]; then
        read -r -p "$(printf '%sSSH private key path (or "password" for agent/password auth) [%s]: %s' "$CYAN" "$DEFAULT_SSH_KEY" "$NC")" key_choice
        SSH_KEY="${key_choice:-$DEFAULT_SSH_KEY}"
    else
        printf '%sDefault SSH key not found; you can enter another key or leave blank for agent/password authentication.%s\n' "$YELLOW" "$NC"
        read -r -p "$(printf '%sSSH private key path: %s' "$CYAN" "$NC")" SSH_KEY
    fi
    if [[ "$SSH_KEY" == password || "$SSH_KEY" == none ]]; then
        SSH_KEY=""
    elif [[ -n "$SSH_KEY" && ! -f "$SSH_KEY" ]]; then
        printf '%sSSH key not found; continuing with ssh-agent/password authentication.%s\n' "$YELLOW" "$NC"
        SSH_KEY=""
    fi
    ssh_base_options
    return 0
}

validate_remote_app_dir() {
    [[ "$APP_DIR" == /* && "$APP_DIR" != *" "* && "$APP_DIR" != */../* &&
        "$APP_DIR" != */.. && "$APP_DIR" != */. &&
        "$APP_DIR" =~ ^/[A-Za-z0-9_./-]+$ ]] || die "Use an absolute remote path without spaces or '..'."
}

cmd_vps_test_email() {
    local VPS_HOST VPS_USER SSH_PORT SSH_KEY APP_DIR
    banner
    collect_vps_login
    prompt_value APP_DIR "Remote install directory" "$DEFAULT_REMOTE_BASE"
    validate_remote_app_dir
    printf '\nTarget: %s@%s:%s · %s\n' "$VPS_USER" "$VPS_HOST" "$SSH_PORT" "$APP_DIR"
    printf '%sThis sends a real test email to the recipients configured on the VPS.%s\n' "$YELLOW" "$NC"
    confirm "Send the VPS test email now?" || { printf 'Test email cancelled.\n'; return 0; }

    printf '%s→ Detecting deployment mode and sending the test email...%s\n' "$CYAN" "$NC"
    if vps_ssh "bash -s -- $APP_DIR" <<'REMOTE'
set -Eeuo pipefail
app_dir="$1"
[[ -d "$app_dir" ]] || { echo "Install directory not found: $app_dir" >&2; exit 30; }
cd "$app_dir"
[[ -f .deploy-mode ]] || { echo "No deployment marker found; deploy the app first." >&2; exit 31; }
mode="$(<.deploy-mode)"
case "$mode" in
    docker)
        printf 'Detected Docker deployment. Sending from the running container...\n'
        docker compose exec -T eb-notifier /usr/local/bin/eb-notifier --test-email --env /dev/null
        ;;
    native)
        [[ -x "$app_dir/eb-notifier" ]] || { echo "Native app binary not found in $app_dir." >&2; exit 32; }
        printf 'Detected native deployment. Sending from the VPS app directory...\n'
        "$app_dir/eb-notifier" --test-email --env "$app_dir/.env"
        ;;
    *)
        echo "Unknown deployment mode in $app_dir/.deploy-mode: $mode" >&2
        exit 33
        ;;
esac
REMOTE
    then
        printf '%s✓ VPS test-email command completed.%s\n' "$GREEN" "$NC"
    else
        die "VPS test email failed. Check the remote error above, SMTP settings, and active recipients."
    fi
}

prepare_deploy_archive() {
    local mode="$1" archive="$2"
    if [[ "$mode" == docker ]]; then
        tar -czf "$archive" -C "$ROOT_DIR" \
            Dockerfile .dockerignore docker-compose.yml docker-entrypoint.sh go.mod config.json config.example.json cmd internal \
            ui/package.json ui/package-lock.json ui/index.html ui/vite.config.js ui/src
    else
        tar -czf "$archive" -C "$ROOT_DIR" \
            "$APP_NAME" config.json ui/dist
    fi
    chmod 600 "$archive"
}

remote_deploy_script() {
    local mode="$1" app_dir="$2" port="$3" archive="$4" use_systemd="$5"
    vps_ssh "bash -s -- $mode $app_dir $port $archive $use_systemd" <<'REMOTE'
set -Eeuo pipefail
mode="$1"
app_dir="$2"
port="$3"
archive="$4"
use_systemd="$5"

mkdir -p "$app_dir"
tar -xzf "$archive" -C "$app_dir"
rm -f "$archive"
chmod 600 "$app_dir/.env"
mkdir -p "$app_dir/data"

if command -v ss >/dev/null 2>&1; then
    listener="$(ss -H -ltn 2>/dev/null | awk -v p=":$port" '$4 ~ (p "$") { print; exit }')"
    if [[ -n "$listener" ]] &&
       [[ ! -f "$app_dir/.deploy-port" || "$(<"$app_dir/.deploy-port")" != "$port" ||
          ! -f "$app_dir/.deploy-mode" || "$(<"$app_dir/.deploy-mode")" != "$mode" ]]; then
        printf 'Port %s is already in use by another process. Choose a different app port.\n' "$port" >&2
        printf '%s\n' "$listener" >&2
        exit 20
    fi
fi

if [[ "$mode" == docker ]]; then
    command -v docker >/dev/null 2>&1 || { echo 'Docker is not installed on the VPS.' >&2; exit 21; }
    docker compose version >/dev/null 2>&1 || { echo 'Docker Compose plugin is not available on the VPS.' >&2; exit 22; }
    cd "$app_dir"
    APP_PORT="$port" docker compose up -d --build
    container_id="$(APP_PORT="$port" docker compose ps -q eb-notifier)"
    if [[ -z "$container_id" ]]; then
        docker compose logs --no-color --tail=40 >&2
        exit 23
    fi
    healthy=''
    for _ in {1..45}; do
        healthy="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$container_id" 2>/dev/null || true)"
        [[ "$healthy" == healthy ]] && break
        [[ "$healthy" == unhealthy || "$healthy" == exited ]] && break
        sleep 2
    done
    if [[ "$healthy" != healthy ]]; then
        docker compose ps >&2
        docker compose logs --no-color --tail=50 >&2
        echo "Docker app did not become healthy (status: ${healthy:-unknown})." >&2
        exit 24
    fi
else
    chmod +x "$app_dir/eb-notifier"
    cp -n "$app_dir/config.json" "$app_dir/data/config.json"
    if [[ "$use_systemd" == yes ]]; then
        command -v systemctl >/dev/null 2>&1 || { echo 'systemd is not available; choose native background mode instead.' >&2; exit 25; }
        printf 'Native app files are ready for systemd.\n'
        exit 0
    else
        pid_file="$app_dir/data/eb-notifier.pid"
        if [[ -f "$pid_file" ]]; then
            old_pid="$(<"$pid_file")"
            old_command=''
            [[ "$old_pid" =~ ^[0-9]+$ && -r "/proc/$old_pid/cmdline" ]] &&
                old_command="$(tr '\0' ' ' <"/proc/$old_pid/cmdline")"
            if [[ "$old_command" == "$app_dir/eb-notifier "* ]] && kill -0 "$old_pid" 2>/dev/null; then
                kill "$old_pid"
                for _ in {1..20}; do
                    kill -0 "$old_pid" 2>/dev/null || break
                    sleep 1
                done
                if kill -0 "$old_pid" 2>/dev/null; then
                    echo "Previous notifier process $old_pid did not stop; refusing to start a duplicate." >&2
                    exit 28
                fi
            elif [[ -n "$old_command" ]]; then
                echo "Refusing to stop unrelated process in $pid_file (PID $old_pid)." >&2
                exit 27
            fi
        fi
        cd "$app_dir"
        nohup "$app_dir/eb-notifier" --port "$port" --env "$app_dir/.env" \
            --ui-dir "$app_dir/ui/dist" >>"$app_dir/data/notifier.log" 2>&1 &
        echo "$!" >"$pid_file"
    fi

    ready=''
    for _ in {1..30}; do
        if command -v curl >/dev/null 2>&1; then
            curl -fsS --max-time 2 "http://127.0.0.1:$port/api/health" >/dev/null 2>&1 && { ready=yes; break; }
        elif command -v wget >/dev/null 2>&1; then
            wget -q -T 2 -O /dev/null "http://127.0.0.1:$port/api/health" && { ready=yes; break; }
        else
            ss -H -ltn 2>/dev/null | awk -v p=":$port" '$4 ~ (p "$") { found=1 } END { exit !found }' && { ready=yes; break; }
        fi
        sleep 2
    done
    if [[ "$ready" != yes ]]; then
        if [[ "$use_systemd" != yes ]]; then
            tail -n 50 "$app_dir/data/notifier.log" >&2 || true
        fi
        echo 'Native app failed its startup/health check.' >&2
        exit 26
    fi
fi

printf '%s\n' "$port" >"$app_dir/.deploy-port"
printf '%s\n' "$mode" >"$app_dir/.deploy-mode"
printf 'Deployment ready on port %s (%s).\n' "$port" "$mode"
REMOTE
}

install_native_systemd() {
    local app_dir="$1" port="$2" user="$3"
    local unit_file remote_unit
    unit_file="$(mktemp "${TMPDIR:-/tmp}/eb-notifier.service.XXXXXX")"
    remote_unit="/tmp/eb-notifier-${$}.service"
    cat >"$unit_file" <<UNIT
[Unit]
Description=EB Shutdown Notifier
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=$user
WorkingDirectory=$app_dir
EnvironmentFile=$app_dir/.env
ExecStart=$app_dir/eb-notifier --port $port --env $app_dir/.env --ui-dir $app_dir/ui/dist
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
UNIT
    chmod 600 "$unit_file"
    vps_scp "$unit_file" "$remote_unit"
    rm -f -- "$unit_file"
    ssh -tt "${SSH_OPTIONS[@]}" "$VPS_USER@$VPS_HOST" \
        "sudo install -m 644 '$remote_unit' /etc/systemd/system/eb-notifier.service && sudo systemctl daemon-reload && sudo systemctl enable eb-notifier.service >/dev/null && sudo systemctl restart eb-notifier.service && rm -f '$remote_unit'"
}

check_native_systemd_health() {
    local port="$1"
    vps_ssh "bash -s -- $port" <<'REMOTE'
set -u
port="$1"
for _ in {1..30}; do
    if command -v curl >/dev/null 2>&1; then
        curl -fsS --max-time 2 "http://127.0.0.1:$port/api/health" >/dev/null 2>&1 && exit 0
    elif command -v wget >/dev/null 2>&1; then
        wget -q -T 2 -O /dev/null "http://127.0.0.1:$port/api/health" && exit 0
    elif ss -H -ltn 2>/dev/null | awk -v p=":$port" '$4 ~ (p "$") { found=1 } END { exit !found }'; then
        exit 0
    fi
    sleep 2
done
exit 1
REMOTE
    local result=$?
    if (( result != 0 )); then
        ssh -tt "${SSH_OPTIONS[@]}" "$VPS_USER@$VPS_HOST" \
            'sudo systemctl status --no-pager eb-notifier.service; sudo journalctl -u eb-notifier.service --no-pager -n 50' || true
        return "$result"
    fi
}

check_remote_port() {
    local result
    result="$(vps_ssh "bash -s -- $APP_DIR $WEB_PORT $mode" <<'REMOTE'
set -u
app_dir="$1"
port="$2"
mode="$3"
if ! command -v ss >/dev/null 2>&1; then
    echo UNKNOWN
    exit 0
fi
listener="$(ss -H -ltn 2>/dev/null | awk -v p=":$port" '$4 ~ (p "$") { print; exit }')"
if [[ -z "$listener" ]]; then
    echo FREE
elif [[ -f "$app_dir/.deploy-port" && "$(<"$app_dir/.deploy-port")" == "$port" &&
        -f "$app_dir/.deploy-mode" && "$(<"$app_dir/.deploy-mode")" == "$mode" ]]; then
    echo OWN_APP
else
    printf 'BUSY: %s\n' "$listener"
fi
REMOTE
)" || die "Could not check the selected port on the VPS."
    printf '%s' "$result"
}

deploy_vps() {
    local mode="${1:-}"
    banner
    ensure_env
    if [[ -z "$mode" ]]; then
        printf '%sChoose deployment mode:%s\n' "$BOLD" "$NC"
        printf '  %s1)%s Docker Compose (recommended)\n  %s2)%s Native Linux + systemd (no Docker)\n' \
            "$GREEN" "$NC" "$MAGENTA" "$NC"
        local choice
        local default_choice=1
        [[ "$DEFAULT_DEPLOY_MODE" == native ]] && default_choice=2
        read -r -p "Select [$default_choice]: " choice
        case "${choice:-$default_choice}" in
            1) mode=docker ;;
            2) mode=native ;;
            *) die "Choose 1 or 2." ;;
        esac
    fi

    local VPS_HOST VPS_USER SSH_PORT SSH_KEY WEB_PORT REMOTE_HOME APP_DIR REMOTE_ARCH
    collect_vps_login
    prompt_value WEB_PORT "Browser/web port for this app" "$PORT"
    valid_port "$WEB_PORT" || die "Choose a port from 1024 through 65535."

    printf '\n%s→ Checking SSH connection to %s@%s:%s (deployment has not started yet)...%s\n' \
        "$CYAN" "$VPS_USER" "$VPS_HOST" "$SSH_PORT" "$NC"
    local remote_info
    remote_info="$(vps_ssh 'printf "%s\n" "$(uname -s)" "$HOME" "$(uname -m)"')" ||
        die "Could not connect. Check the VPS host, SSH user, port, key/password, and network access."
    local -a remote_fields
    mapfile -t remote_fields <<<"$remote_info"
    [[ "${remote_fields[0]:-}" == Linux ]] || die "The target server must run Linux."
    REMOTE_HOME="${remote_fields[1]:-}"
    REMOTE_ARCH="${remote_fields[2]:-}"
    [[ "$REMOTE_HOME" == /* ]] || die "Could not determine the VPS user's home directory."
    printf '%s✓ SSH connected%s · Linux %s · %s\n' "$GREEN" "$NC" "$REMOTE_ARCH" "$REMOTE_HOME"
    prompt_value APP_DIR "Remote install directory" "$DEFAULT_REMOTE_BASE"
    validate_remote_app_dir

    while true; do
        printf '%s→ Checking whether TCP/%s is available...%s\n' "$CYAN" "$WEB_PORT" "$NC"
        local port_result
        port_result="$(check_remote_port)"
        case "$port_result" in
            BUSY:*)
                printf '%sPort %s is already occupied:%s %s\n' "$YELLOW" "$WEB_PORT" "$NC" "${port_result#BUSY: }"
                prompt_value WEB_PORT "Choose a different unused browser port"
                valid_port "$WEB_PORT" || die "Choose a port from 1024 through 65535."
                ;;
            OWN_APP) printf '%s✓ Port belongs to this app’s existing deployment.%s\n' "$GREEN" "$NC"; break ;;
            UNKNOWN) printf '%sPort-check utility unavailable; the startup health check will verify the selected port.%s\n' "$YELLOW" "$NC"; break ;;
            *) printf '%s✓ Port %s is available.%s\n' "$GREEN" "$WEB_PORT" "$NC"; break ;;
        esac
    done

    if [[ "$mode" == docker ]]; then
        printf '%s→ Checking Docker and Compose on the VPS...%s\n' "$CYAN" "$NC"
        vps_ssh 'command -v docker >/dev/null && docker compose version >/dev/null' ||
            die "Docker Engine and the Docker Compose plugin must be installed on the VPS."
        printf '%s✓ Docker and Compose are available.%s\n' "$GREEN" "$NC"
    fi

    local use_systemd=no
    if [[ "$mode" == native ]]; then
        if confirm "Use systemd for restart-on-failure and start-on-boot (requires sudo)?" yes; then
            use_systemd=yes
            printf '%s→ Checking systemd/sudo access...%s\n' "$CYAN" "$NC"
            ssh -tt "${SSH_OPTIONS[@]}" "$VPS_USER@$VPS_HOST" 'sudo -v && command -v systemctl >/dev/null' ||
                die "Systemd/sudo check failed. Re-run and choose background mode, or enable sudo/systemd on the VPS."
        fi
        case "$REMOTE_ARCH" in
            x86_64|amd64) REMOTE_ARCH=amd64 ;;
            aarch64|arm64) REMOTE_ARCH=arm64 ;;
            *) die "Unsupported VPS architecture: ${REMOTE_ARCH:-unknown}." ;;
        esac
    fi

    printf '\n%sDeployment summary%s\n' "$BOLD" "$NC"
    printf '  Server:  %s@%s:%s\n  App:     %s\n  Mode:    %s\n  Web:     http://%s:%s/\n' \
        "$VPS_USER" "$VPS_HOST" "$SSH_PORT" "$APP_DIR" "$mode" "$VPS_HOST" "$WEB_PORT"
    printf '%sOnly this app directory and selected web port are used; no domain or other project ports are changed.%s\n\n' "$DIM" "$NC"
    confirm "Start deployment now?" || { printf 'Deployment cancelled.\n'; return; }

    local archive remote_archive
    archive="$(mktemp "${TMPDIR:-/tmp}/eb-notifier-deploy.XXXXXX.tar.gz")"
    remote_archive="/tmp/eb-notifier-deploy-${$}.tar.gz"
    trap 'rm -f -- "$archive"' EXIT
    if [[ "$mode" == native ]]; then
        build_ui
        printf '%s→ Building Linux %s backend...%s\n' "$CYAN" "$REMOTE_ARCH" "$NC"
        (cd "$ROOT_DIR" && CGO_ENABLED=0 GOOS=linux GOARCH="$REMOTE_ARCH" \
            go build -trimpath -ldflags="-s -w -X main.version=3.0.0 -X main.buildTime=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
            -o "${ROOT_DIR}/${APP_NAME}" ./cmd/server)
    fi
    prepare_deploy_archive "$mode" "$archive"
    printf '%s→ Uploading deployment files...%s\n' "$CYAN" "$NC"
    vps_ssh "mkdir -p $APP_DIR"
    vps_scp "$archive" "$remote_archive"
    vps_scp "$ENV_FILE" "$APP_DIR/.env"
    printf '%s→ Building/starting on the VPS and checking health...%s\n' "$CYAN" "$NC"
    remote_deploy_script "$mode" "$APP_DIR" "$WEB_PORT" "$remote_archive" "$use_systemd" ||
        die "Deployment did not complete. Resolve the error above, then run deploy again."
    if [[ "$mode" == native && "$use_systemd" == yes ]]; then
        install_native_systemd "$APP_DIR" "$WEB_PORT" "$VPS_USER" ||
            die "Could not install or start the native systemd service."
        check_native_systemd_health "$WEB_PORT" ||
            die "Native app failed its startup/health check."
        vps_ssh "printf '%s\n' $WEB_PORT > $APP_DIR/.deploy-port && printf '%s\n' native > $APP_DIR/.deploy-mode"
    fi

    printf '%s✓ App health check passed; deployment is running.%s\n' "$GREEN" "$NC"
    if confirm "Add a UFW allow rule for TCP/$WEB_PORT on the VPS?"; then
        ssh -tt "${SSH_OPTIONS[@]}" "$VPS_USER@$VPS_HOST" \
            "if command -v ufw >/dev/null 2>&1; then sudo ufw allow ${WEB_PORT}/tcp; else echo 'ufw is not installed; open this port in your VPS firewall.'; fi" ||
            printf '%sCould not change UFW. Open TCP/%s in the VPS firewall manually.%s\n' "$YELLOW" "$WEB_PORT" "$NC"
    fi
    printf '\n%s✓ Deployment complete%s\n' "$GREEN" "$NC"
    printf 'Open %shttp://%s:%s/%s in your browser.\n' "$BOLD" "$VPS_HOST" "$WEB_PORT" "$NC"
    printf '%sIf the page is unreachable, allow TCP/%s in the VPS provider firewall/security group too.%s\n' "$DIM" "$WEB_PORT" "$NC"
    if [[ "$mode" == native && "$use_systemd" != yes ]]; then
        printf '%sNative background mode will not automatically restart after a VPS reboot.%s\n' "$YELLOW" "$NC"
    fi
    rm -f -- "$archive"
    trap - EXIT
}

cmd_tui() {
    while true; do
        clear
        banner
        printf '%s  1)%s Deploy to VPS (Docker or native)\n' "$GREEN" "$NC"
        printf '%s  2)%s Build locally\n' "$CYAN" "$NC"
        printf '%s  3)%s Start local app\n  4) Stop local app\n  5) Local status\n' "$MAGENTA" "$NC"
        printf '  6) Local logs\n  7) Docker Compose up locally\n  8) Docker Compose down\n  9) Send VPS test email\n  q) Quit\n\n'
        local choice
        read -r -p "Select an option: " choice
        case "$choice" in
            1) deploy_vps ;;
            2) cmd_build ;;
            3) cmd_start ;;
            4) cmd_stop ;;
            5) cmd_status ;;
            6) tail -n 100 "${ROOT_DIR}/data/notifier.log" 2>/dev/null || printf 'No local log yet.\n' ;;
            7) cmd_docker_up ;;
            8) cmd_docker_down ;;
            9) cmd_vps_test_email ;;
            q|Q) break ;;
            *) printf '%sChoose one of the listed options.%s\n' "$YELLOW" "$NC" ;;
        esac
        [[ -t 0 ]] && read -r -p "Press Enter to continue..." _
    done
}

main() {
    local command="${1:-}"
    if [[ -z "$command" ]]; then
        cmd_tui
        return
    fi
    shift || true
    local log_lines=100
    while (($#)); do
        case "$1" in
            --port) (($# >= 2)) || die "--port requires a value"; PORT="$2"; shift 2 ;;
            --env) (($# >= 2)) || die "--env requires a path"; ENV_FILE="$2"; shift 2 ;;
            *)
                if [[ "$command" == logs && "$1" =~ ^[0-9]+$ ]]; then
                    log_lines="$1"
                    shift
                else
                    die "Unknown option: $1"
                fi
                ;;
        esac
    done
    valid_port "$PORT" || die "Port must be between 1024 and 65535."
    case "$command" in
        deploy) deploy_vps ;;
        deploy-docker) deploy_vps docker ;;
        deploy-native) deploy_vps native ;;
        build) cmd_build ;;
        start) cmd_start ;;
        stop) cmd_stop ;;
        restart) cmd_restart ;;
        status) cmd_status ;;
        logs) tail -n "$log_lines" "${ROOT_DIR}/data/notifier.log" ;;
        follow-logs) tail -f "${ROOT_DIR}/data/notifier.log" ;;
        once) cmd_once ;;
        test-email) cmd_test_email ;;
        vps-test-email) cmd_vps_test_email ;;
        docker-compose-up) cmd_docker_up ;;
        docker-compose-down) cmd_docker_down ;;
        help|-h|--help) show_help ;;
        *) show_help; die "Unknown command: $command" ;;
    esac
}

main "$@"
