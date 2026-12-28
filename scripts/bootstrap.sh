#!/usr/bin/env bash
set -euo pipefail

# Rapid multi-region 3x-ui bootstrapper supporting Local standalone and Remote agent modes.
# Usage examples:
#   bash <(curl -fsSL https://raw.githubusercontent.com/danielhelloworld/ProxyDeployment/main/scripts/bootstrap.sh) --mode local --region auto --protocol vless-reality
#   bash <(curl -fsSL https://raw.githubusercontent.com/danielhelloworld/ProxyDeployment/main/scripts/bootstrap.sh) --mode agent --master https://master.example.com:2053 --join-token xui_join_... --region JP

GITHUB_REPO="${XUI_GITHUB_REPO:-danielhelloworld/ProxyDeployment}"
RELEASE_CHANNEL="${XUI_RELEASE_CHANNEL:-latest}"
FORCE_UPDATE=0
MODE="${XUI_DEPLOY_MODE:-local}"
REGION="${XUI_DEPLOY_REGION:-auto}"
TAGS="${XUI_DEPLOY_TAGS:-}"
PANEL_PORT="${XUI_PORT:-}"
BASE_PATH="${XUI_BASE_PATH:-}"
NODE_NAME="${XUI_NODE_NAME:-}"
MASTER_URL="${XUI_MASTER_URL:-}"
JOIN_TOKEN="${XUI_JOIN_TOKEN:-}"
INIT_PROTOCOL="${XUI_INIT_PROTOCOL:-}"
INIT_DOMAIN="${XUI_INIT_DOMAIN:-}"
BUNDLE_PATH="${XUI_BUNDLE_PATH:-}"
BINARY_SOURCE="${XUI_BINARY_SOURCE:-}"
TUNE_KERNEL=1
OPEN_FIREWALL=1
INSTALL_DIR="${XUI_MAIN_FOLDER:-/usr/local/x-ui}"
DB_DIR="${XUI_DB_FOLDER:-/etc/x-ui}"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[0;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info()  { echo -e "${BLUE}[INFO]${NC} $*"; }
log_ok()    { echo -e "${GREEN}[OK]${NC} $*"; }
log_warn()  { echo -e "${YELLOW}[WARN]${NC} $*"; }
log_err()   { echo -e "${RED}[ERR]${NC} $*" >&2; }

usage() {
  cat <<'EOF'
3x-ui Multi-Region Quick Bootstrapper

Options:
  --mode <local|master|agent>   Deployment mode (default: local)
  --region <auto|HK|JP|US|...>  VPS region code (default: auto)
  --tags <csv>                  Comma-separated node tags (e.g. direct,ai)
  --port <1-65535>              Panel listen port (default: random 20000-49999)
  --base-path <path>            Panel base path (default: random in local/master)
  --node-name <name>            Node display name in agent mode
  --master <url>                Master panel URL (required for --mode agent)
  --join-token <token>          One-time join token minted by Master panel
  --protocol <slug>             Optional initial protocol to deploy via guided wizard
                                (vless-reality|vless-tls|hysteria2|tuic|trojan-tls|shadowsocks-2022|amneziawg)
  --domain <host>               Optional A-record domain for TLS protocols
  --bundle <file>               Optional Portable Bundle JSON to import on boot
  --repo <owner/repo>           GitHub repository for release downloads (default: danielhelloworld/ProxyDeployment)
  --channel <latest|dev>        Release channel to fetch (default: latest, fallback dev-latest)
  --force-update                Re-download and overwrite an existing x-ui installation
  --binary <path|url>           Custom prebuilt x-ui binary path or download URL
  --no-kernel-tune              Skip BBR and UDP buffer sysctl tuning
  --no-firewall                 Skip automatic ufw/firewalld port rules
  -h, --help                    Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --mode)           MODE="$2"; shift 2 ;;
    --region)         REGION="$2"; shift 2 ;;
    --tags)           TAGS="$2"; shift 2 ;;
    --port)           PANEL_PORT="$2"; shift 2 ;;
    --base-path)      BASE_PATH="$2"; shift 2 ;;
    --node-name)      NODE_NAME="$2"; shift 2 ;;
    --master)         MASTER_URL="${2%/}"; shift 2 ;;
    --join-token)     JOIN_TOKEN="$2"; shift 2 ;;
    --protocol)       INIT_PROTOCOL="$2"; shift 2 ;;
    --domain)         INIT_DOMAIN="$2"; shift 2 ;;
    --bundle)         BUNDLE_PATH="$2"; shift 2 ;;
    --repo)           GITHUB_REPO="$2"; shift 2 ;;
    --channel)        RELEASE_CHANNEL="$2"; shift 2 ;;
    --force-update)   FORCE_UPDATE=1; shift ;;
    --binary)         BINARY_SOURCE="$2"; shift 2 ;;
    --no-kernel-tune) TUNE_KERNEL=0; shift ;;
    --no-firewall)    OPEN_FIREWALL=0; shift ;;
    -h|--help)        usage; exit 0 ;;
    *)                log_err "Unknown option: $1"; usage; exit 1 ;;
  esac
done

require_root() {
  if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
    log_err "Please run as root (sudo bash scripts/bootstrap.sh ...)."
    exit 1
  fi
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)   echo "amd64" ;;
    aarch64|arm64)  echo "arm64" ;;
    armv7*)         echo "armv7" ;;
    *)              log_err "Unsupported architecture: $(uname -m)"; exit 1 ;;
  esac
}

install_prereqs() {
  if command -v curl >/dev/null 2>&1 && command -v jq >/dev/null 2>&1; then
    return
  fi
  log_info "Installing prerequisites (curl, jq, tar, ca-certificates)..."
  if command -v apt-get >/dev/null 2>&1; then
    DEBIAN_FRONTEND=noninteractive apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq curl jq tar ca-certificates openssl
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y -q curl jq tar ca-certificates openssl
  elif command -v yum >/dev/null 2>&1; then
    yum install -y -q curl jq tar ca-certificates openssl
  elif command -v apk >/dev/null 2>&1; then
    apk add --no-cache curl jq tar ca-certificates openssl bash
  fi
}

detect_network_and_region() {
  PUBLIC_IPV4="$(curl -4 -fsS --max-time 5 https://api.ipify.org 2>/dev/null || curl -4 -fsS --max-time 5 https://ifconfig.me 2>/dev/null || true)"
  PUBLIC_IPV6="$(curl -6 -fsS --max-time 5 https://api64.ipify.org 2>/dev/null || true)"
  DETECTED_ISP=""
  DETECTED_REGION_NAME=""

  if [[ "${REGION,,}" == "auto" || -z "$REGION" ]]; then
    local geo_json
    geo_json="$(curl -fsS --max-time 5 https://ipinfo.io/json 2>/dev/null || true)"
    if [[ -n "$geo_json" ]] && command -v jq >/dev/null 2>&1; then
      REGION="$(echo "$geo_json" | jq -r '.country // "OTHER"')"
      DETECTED_ISP="$(echo "$geo_json" | jq -r '.org // ""')"
      DETECTED_REGION_NAME="$(echo "$geo_json" | jq -r '.city // ""')"
    else
      REGION="OTHER"
    fi
  fi
  REGION="${REGION^^}"
  log_ok "Detected host IPv4=${PUBLIC_IPV4:-none} IPv6=${PUBLIC_IPV6:-none} Region=${REGION}"
}

tune_kernel_network() {
  [[ "$TUNE_KERNEL" -eq 1 ]] || return
  log_info "Applying BBR and QUIC/UDP socket buffer sysctl tuning..."
  cat >/etc/sysctl.d/99-3x-ui-deploy.conf <<'EOF'
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = bbr
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
net.ipv4.tcp_fastopen = 3
EOF
  sysctl --system >/dev/null 2>&1 || true
}

open_firewall_port() {
  local port="$1"
  local proto="${2:-tcp}"
  [[ "$OPEN_FIREWALL" -eq 1 && -n "$port" ]] || return
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -qi "active"; then
    ufw allow "${port}/${proto}" >/dev/null 2>&1 || true
  elif command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld 2>/dev/null; then
    firewall-cmd --permanent --add-port="${port}/${proto}" >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
  fi
}

install_binary() {
  mkdir -p "$INSTALL_DIR" "$DB_DIR"
  if [[ -n "$BINARY_SOURCE" ]]; then
    if [[ -f "$BINARY_SOURCE" ]]; then
      cp -f "$BINARY_SOURCE" "${INSTALL_DIR}/x-ui"
    else
      log_info "Downloading custom x-ui binary from ${BINARY_SOURCE}..."
      curl -fsSL "$BINARY_SOURCE" -o "${INSTALL_DIR}/x-ui"
    fi
    chmod +x "${INSTALL_DIR}/x-ui"
    return
  fi

  if [[ -x "${INSTALL_DIR}/x-ui" && "$FORCE_UPDATE" -eq 0 ]]; then
    log_info "Reusing existing binary at ${INSTALL_DIR}/x-ui (pass --force-update to refresh)"
    return
  fi

  local arch tmp_dir pkg_name download_ok=0
  arch="$(detect_arch)"
  pkg_name="x-ui-linux-${arch}.tar.gz"
  tmp_dir="$(mktemp -d)"

  local urls=()
  if [[ "$RELEASE_CHANNEL" == "dev" ]]; then
    urls=("https://github.com/${GITHUB_REPO}/releases/download/dev-latest/${pkg_name}")
  else
    urls=(
      "https://github.com/${GITHUB_REPO}/releases/latest/download/${pkg_name}"
      "https://github.com/${GITHUB_REPO}/releases/download/dev-latest/${pkg_name}"
    )
  fi

  for url in "${urls[@]}"; do
    log_info "Downloading release package ${url}..."
    if curl -fL --retry 3 --retry-delay 2 --max-time 180 "$url" -o "${tmp_dir}/${pkg_name}"; then
      download_ok=1
      break
    fi
    log_warn "Release archive unavailable at ${url}, trying next fallback..."
  done

  if [[ "$download_ok" -eq 1 ]]; then
    tar -xzf "${tmp_dir}/${pkg_name}" -C "${tmp_dir}"
    if [[ -d "${tmp_dir}/x-ui" ]]; then
      cp -rf "${tmp_dir}/x-ui/." "${INSTALL_DIR}/"
      chmod +x "${INSTALL_DIR}/x-ui"
      [[ -f "${INSTALL_DIR}/x-ui.sh" ]] && chmod +x "${INSTALL_DIR}/x-ui.sh"
      find "${INSTALL_DIR}/bin" -maxdepth 1 -type f \( -name 'xray-*' -o -name 'mtg-*' \) -exec chmod +x {} + 2>/dev/null || true
      rm -rf "$tmp_dir"
      log_ok "Installed prebuilt release bundle from ${GITHUB_REPO} (linux-${arch})."
      return
    fi
  fi
  rm -rf "$tmp_dir"

  local script_dir repo_root
  script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  repo_root="$(cd "${script_dir}/.." && pwd)"
  if [[ -f "${repo_root}/go.mod" ]] && command -v go >/dev/null 2>&1; then
    log_info "Building x-ui from local repository source..."
    mkdir -p "${repo_root}/internal/web/dist"
    touch "${repo_root}/internal/web/dist/.gitkeep"
    (cd "$repo_root" && CGO_ENABLED=1 go build -o "${INSTALL_DIR}/x-ui" .)
    chmod +x "${INSTALL_DIR}/x-ui"
    return
  fi

  log_info "Falling back to upstream install.sh for linux-${arch}..."
  if [[ -f "${repo_root}/install.sh" ]]; then
    XUI_NONINTERACTIVE=1 bash "${repo_root}/install.sh"
  else
    log_err "Could not download release package from ${GITHUB_REPO}. Wait for GitHub Actions Release build or pass --binary <path|url>."
    exit 1
  fi
}

write_systemd_unit() {
  local env_file="/etc/default/x-ui"
  cat >"$env_file" <<EOF
XUI_DEPLOY_MODE=${MODE}
XUI_DEPLOY_REGION=${REGION}
XUI_DEPLOY_TAGS=${TAGS}
XUI_DB_FOLDER=${DB_DIR}
EOF

  if command -v systemctl >/dev/null 2>&1; then
    cat >/etc/systemd/system/x-ui.service <<EOF
[Unit]
Description=3x-ui Deploy Studio Service (${MODE})
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=${INSTALL_DIR}
EnvironmentFile=-${env_file}
ExecStart=${INSTALL_DIR}/x-ui
Restart=on-failure
RestartSec=3s
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF
    systemctl daemon-reload
    systemctl enable x-ui >/dev/null 2>&1 || true
    systemctl restart x-ui
  fi
}

wait_panel_ready() {
  local port="$1"
  local base_url="http://127.0.0.1:${port}"
  for _ in $(seq 1 25); do
    if curl -fsS --max-time 2 "${base_url}/csrf-token" >/dev/null 2>&1 || \
       curl -kfsS --max-time 2 "https://127.0.0.1:${port}/csrf-token" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  log_warn "Panel did not respond within 25s; continuing."
}

enroll_remote_agent() {
  [[ "$MODE" == "agent" ]] || return
  if [[ -z "$MASTER_URL" || -z "$JOIN_TOKEN" ]]; then
    log_err "--mode agent requires --master <url> and --join-token <token>."
    exit 1
  fi

  local api_token node_name addr payload resp ca_pem
  api_token="$("${INSTALL_DIR}/x-ui" setting -getApiToken 2>/dev/null | awk '/^apiToken:/ {print $2}' | tail -n1 | tr -d '\r' || true)"
  node_name="${NODE_NAME:-${REGION,,}-$(hostname -s)}"
  addr="${PUBLIC_IPV4:-$(hostname -I | awk '{print $1}')}"

  payload="$(jq -n \
    --arg token "$JOIN_TOKEN" \
    --arg name "$node_name" \
    --arg address "$addr" \
    --argjson port "$PANEL_PORT" \
    --arg basePath "${BASE_PATH:-/}" \
    --arg apiToken "$api_token" \
    --arg regionCode "$REGION" \
    --arg regionName "${DETECTED_REGION_NAME:-$REGION}" \
    --arg isp "$DETECTED_ISP" \
    --arg ipv4 "$PUBLIC_IPV4" \
    --arg ipv6 "$PUBLIC_IPV6" \
    '{token:$token,name:$name,address:$address,port:$port,scheme:"http",basePath:$basePath,apiToken:$apiToken,regionCode:$regionCode,regionName:$regionName,isp:$isp,publicIpv4:$ipv4,publicIpv6:$ipv6}')"

  log_info "Enrolling remote agent '${node_name}' (${REGION}) with Master ${MASTER_URL}..."
  resp="$(curl -kfsS -X POST "${MASTER_URL}/deploy/enroll" -H "Content-Type: application/json" -d "$payload")"
  if [[ "$(echo "$resp" | jq -r '.success // false')" != "true" ]]; then
    log_err "Agent enrollment failed: $(echo "$resp" | jq -r '.msg // "unknown error"')"
    exit 1
  fi

  ca_pem="$(echo "$resp" | jq -r '.obj.masterMtlsCaCert // ""')"
  if [[ -n "$ca_pem" ]]; then
    printf '%s\n' "$ca_pem" > "${DB_DIR}/master-mtls-ca.pem"
    chmod 600 "${DB_DIR}/master-mtls-ca.pem"
  fi
  log_ok "Agent enrolled! Node ID=$(echo "$resp" | jq -r '.obj.nodeId') Region=${REGION}"
}

post_boot_automation() {
  local api_token panel_url
  api_token="$("${INSTALL_DIR}/x-ui" setting -getApiToken 2>/dev/null | awk '/^apiToken:/ {print $2}' | tail -n1 | tr -d '\r' || true)"
  [[ -n "$api_token" ]] || return
  panel_url="http://127.0.0.1:${PANEL_PORT}${BASE_PATH%/}"

  # Save detected region/IP metadata onto local node (nodeId=0).
  curl -fsS -X POST "${panel_url}/panel/api/deploy/nodeMeta" \
    -H "Authorization: Bearer ${api_token}" \
    -H "Content-Type: application/json" \
    -d "$(jq -n --arg rc "$REGION" --arg rn "${DETECTED_REGION_NAME:-$REGION}" --arg isp "$DETECTED_ISP" --arg v4 "$PUBLIC_IPV4" --arg v6 "$PUBLIC_IPV6" --arg d "$INIT_DOMAIN" \
      '{nodeId:0,regionCode:$rc,regionName:$rn,isp:$isp,publicIpv4:$v4,publicIpv6:$v6,defaultDomain:$d}')" >/dev/null 2>&1 || true

  if [[ -n "$BUNDLE_PATH" && -f "$BUNDLE_PATH" ]]; then
    log_info "Importing Portable Bundle from ${BUNDLE_PATH}..."
    local import_payload
    import_payload="$(jq -n --slurpfile b "$BUNDLE_PATH" '{bundle:$b[0],overwrite:true}')"
    curl -fsS -X POST "${panel_url}/panel/api/deploy/bundle/import" \
      -H "Authorization: Bearer ${api_token}" \
      -H "Content-Type: application/json" \
      -d "$import_payload" >/dev/null
    log_ok "Portable Bundle imported."
  fi

  if [[ -n "$INIT_PROTOCOL" ]]; then
    log_info "Deploying initial protocol '${INIT_PROTOCOL}' via Guided Wizard..."
    local deploy_resp deployed_port link
    deploy_resp="$(curl -fsS -X POST "${panel_url}/panel/api/deploy/wizard/deploy" \
      -H "Authorization: Bearer ${api_token}" \
      -H "Content-Type: application/json" \
      -d "$(jq -n --arg p "$INIT_PROTOCOL" --arg r "$REGION" --arg d "$INIT_DOMAIN" \
        '{protocolSlug:$p,regionCode:$r,domain:$d}')")"
    if [[ "$(echo "$deploy_resp" | jq -r '.success // false')" == "true" ]]; then
      deployed_port="$(echo "$deploy_resp" | jq -r '.obj.inbound.port // ""')"
      open_firewall_port "$deployed_port" tcp
      open_firewall_port "$deployed_port" udp
      link="$(echo "$deploy_resp" | jq -r '.obj.customLinks[0] // .obj.rawLinks[0] // ""')"
      log_ok "Protocol '${INIT_PROTOCOL}' deployed on port ${deployed_port}!"
      [[ -n "$link" ]] && echo -e "${GREEN}Share Link:${NC} ${link}"
    else
      log_warn "Initial protocol deploy failed: $(echo "$deploy_resp" | jq -r '.msg // "unknown"')"
    fi
  fi
}

main() {
  require_root
  install_prereqs
  detect_network_and_region
  tune_kernel_network

  if [[ -z "$PANEL_PORT" ]]; then
    PANEL_PORT="$((20000 + RANDOM % 30000))"
  fi
  if [[ -z "$BASE_PATH" ]]; then
    if [[ "$MODE" == "agent" ]]; then
      BASE_PATH="/"
    else
      BASE_PATH="/$(openssl rand -hex 6)/"
    fi
  fi

  install_binary
  "${INSTALL_DIR}/x-ui" setting -port "$PANEL_PORT" -webBasePath "$BASE_PATH" >/dev/null 2>&1 || true
  open_firewall_port "$PANEL_PORT" tcp

  write_systemd_unit
  wait_panel_ready "$PANEL_PORT"
  post_boot_automation
  enroll_remote_agent

  echo ""
  log_ok "============================================================"
  log_ok "3x-ui Deploy Studio is ready!"
  log_ok "  Mode      : ${MODE}"
  log_ok "  Region    : ${REGION}"
  if [[ "$MODE" != "agent" ]]; then
    log_ok "  Panel URL : http://${PUBLIC_IPV4:-<VPS_IP>}:${PANEL_PORT}${BASE_PATH}panel/deploy"
  else
    log_ok "  Agent API : Headless remote-control mode (Web UI hidden)"
  fi
  log_ok "============================================================"
}

main "$@"
