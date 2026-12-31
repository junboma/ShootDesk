#!/bin/bash
# Read-only diagnostics. Never print, save or send the API token.
set -u
export LC_ALL=C

report_number() {
  case "$2" in ''|*[!0-9]*) printf '%s=unavailable\n' "$1" ;; *) printf '%s=%s\n' "$1" "$2" ;; esac
}

report_installed_manifest() {
  awk -F= '/^[[:space:]]*(appname|version|micro_app|os_min_version)[[:space:]]*=/ {key=$1; value=$2; gsub(/[[:space:]]/,"",key); gsub(/^[[:space:]]+|[[:space:]]+$/,"",value); if (value ~ /^[a-zA-Z0-9._-]+$/) print "installed_"key"="value}' "$1"
}

report_runtime_environment() {
  local environment_file="$1" entry name value token="" token_seen=no
  if [ ! -r "$environment_file" ]; then
    printf '%s\n' 'process_environment_readable=no' '请由 NAS 管理员在终端运行此脚本。'
    return 1
  fi
  printf '%s\n' 'process_environment_readable=yes'
  while IFS= read -r -d '' entry; do
    name="${entry%%=*}"; value="${entry#*=}"
    case "$name" in
      TRIM_API_TOKEN) token="$value"; token_seen=yes ;;
      TRIM_APPNAME|TRIM_USERNAME)
        if [ "$value" = lumotionflow ]; then printf '%s_matches_lumotionflow=yes\n' "$name"; else printf '%s_matches_lumotionflow=no\n' "$name"; fi ;;
      TRIM_UID|TRIM_GID|TRIM_RUN_UID|TRIM_RUN_GID) report_number "$name" "$value" ;;
      TRIM_APPVER|TRIM_SYS_VERSION)
        if [[ "$value" =~ ^[0-9]+\.[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]; then printf '%s=%s\n' "$name" "$value"; else printf '%s=unexpected-format\n' "$name"; fi ;;
      TRIM_APP_STATUS)
        case "$value" in INSTALL|START|UPGRADE|UNINSTALL|STOP|CONFIG) printf 'TRIM_APP_STATUS=%s\n' "$value" ;; *) printf '%s\n' 'TRIM_APP_STATUS=unexpected-format' ;; esac ;;
    esac
  done < "$environment_file"
  if [ "$token_seen" = yes ] && [ -n "$token" ]; then printf '%s\n' 'api_token_present=yes'; else printf '%s\n' 'api_token_present=no'; fi
  printf 'api_token_length=%s\n' "${#token}"
  case "$token" in [Bb][Ee][Aa][Rr][Ee][Rr]' '*) printf '%s\n' 'api_token_has_bearer_prefix=yes' ;; *) printf '%s\n' 'api_token_has_bearer_prefix=no' ;; esac
  if [[ "$token" =~ [[:space:]] ]]; then printf '%s\n' 'api_token_has_whitespace=yes'; else printf '%s\n' 'api_token_has_whitespace=no'; fi
  case "${token:0:1}${token: -1}" in *\"*|*\'*) printf '%s\n' 'api_token_has_outer_quotes=yes' ;; *) printf '%s\n' 'api_token_has_outer_quotes=no' ;; esac
  unset token value entry
}

main() {
  local app_root=/var/apps/lumotionflow pid="" binary="" expected="" scope
  printf '%s\n' 'Lumotion Flow fnOS API diagnostic v1 (read-only)'
  report_number diagnostic_user_uid "$(id -u)"
  if [ ! -f "$app_root/manifest" ]; then printf '%s\n' 'app_manifest=not-found'; return 1; fi
  printf '%s\n' 'app_manifest=found'
  report_installed_manifest "$app_root/manifest"
  for scope in trim.file.sharedAccess trim.file.userAcl trim.file.path; do
    if grep -Fq "\"$scope\"" "$app_root/config/resource" 2>/dev/null; then printf 'declared_%s=yes\n' "$scope"; else printf 'declared_%s=no\n' "$scope"; fi
  done
  if [ -S /var/run/trim_open_gateway_apiscope.socket ]; then
    stat -c 'api_socket_mode=%a api_socket_uid=%u api_socket_gid=%g' /var/run/trim_open_gateway_apiscope.socket
  else printf '%s\n' 'api_socket=not-found'; fi
  if [ -r "$app_root/var/app.pid" ]; then IFS= read -r pid < "$app_root/var/app.pid" || true; fi
  case "$pid" in ''|*[!0-9]*) printf '%s\n' 'app_pid=missing-or-invalid'; return 1 ;; esac
  [ "$pid" -gt 1 ] || { printf '%s\n' 'app_pid=invalid'; return 1; }
  [ -d "/proc/$pid" ] || { printf '%s\n' 'app_process=not-running'; return 1; }
  printf 'app_pid=%s\n' "$pid"
  binary="$(readlink "/proc/$pid/exe" 2>/dev/null || true)"
  expected="$(readlink -f "$app_root/target/bin/lumotionflow" 2>/dev/null || true)"
  if [ -n "$expected" ] && { [ "$binary" = "$expected" ] || [ "$binary" = "$expected (deleted)" ]; }; then
    printf '%s\n' 'process_binary_matches_app=yes'
  else
    printf '%s\n' 'process_binary_matches_app=no' '未确认 PID 属于本应用，停止读取进程环境。'
    return 1
  fi
  case "$binary" in *' (deleted)') printf '%s\n' 'process_binary_deleted=yes' ;; *) printf '%s\n' 'process_binary_deleted=no' ;; esac
  if [ -r "/proc/$pid/status" ]; then awk '/^Uid:/ {print "process_uid="$2} /^Gid:/ {print "process_gid="$2}' "/proc/$pid/status"; fi
  report_runtime_environment "/proc/$pid/environ" || return 1
  printf '%s\n' 'recent_api_statuses:'
  if [ -r "$app_root/var/app.log" ]; then
    tail -n 200 "$app_root/var/app.log" | sed -n 's/.*\[fnos-api\] \(method=trim\.[A-Za-z.]* http=[0-9]* code=[0-9]* token_present=[a-z]*\).*/\1/p' | tail -n 10
  fi
}

if [[ "${BASH_SOURCE[0]}" = "$0" ]]; then main "$@"; fi
