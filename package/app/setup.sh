#!/bin/bash
# Shared by lifecycle validation and the service launcher. Never evaluate wizard input.
prepare_runtime_permissions() {
  local program="${TRIM_APPDEST:?Missing TRIM_APPDEST}/bin/lumotionflow"
  if [ ! -f "$program" ] || [ -L "$program" ]; then
    setup_error "服务程序缺失或为符号链接，请重新安装。"
    return 1
  fi
  # Windows archive mode bits do not carry Unix execute permissions. Initialize
  # only the shipped program, without changing owners or requesting root mode.
  if [ ! -x "$program" ]; then
    chmod 0755 -- "$program" || { setup_error "无法设置服务程序执行权限，请检查安装目录。"; return 1; }
  fi
}

private_data_ready() {
  local receipt="${TRIM_PKGVAR:?Missing TRIM_PKGVAR}/.data-reset-v5.done"
  if [ -L "$receipt" ] || { [ -e "$receipt" ] && { [ ! -f "$receipt" ] || [ "$(cat -- "$receipt")" != done ]; }; }; then
    setup_error "应用数据初始化未完成，请检查安装日志；为避免覆盖资料，当前没有再次清空或启动。"
    return 1
  fi
}

# An explicitly confirmed, one-time installer action. Never called by start.
# A completion receipt prevents persisted wizard fields from resetting new data
# on a later configuration save or upgrade.
reset_private_data_if_requested() (
  case "${wizard_data_action:-keep}" in
    keep|'') return 0 ;;
    reset) ;;
    *) setup_error "应用数据处理选项无效。"; return 1 ;;
  esac
  if [ "${wizard_data_confirm:-}" != '清空应用数据' ]; then
    setup_error "清空应用数据前，请在确认栏完整输入“清空应用数据”。"
    return 1
  fi
  local root data_dir receipt marker pid
  root="$(CDPATH='' cd -P -- "${TRIM_PKGVAR:-}" 2>/dev/null && pwd -P)" || { setup_error "无法定位应用私有数据目录。"; return 1; }
  case "$root" in /) setup_error "拒绝在系统根目录初始化应用数据。"; return 1 ;; /*) ;; *) setup_error "应用私有目录必须是绝对路径。"; return 1 ;; esac
  data_dir="$root/data"
  receipt="$root/.data-reset-v5.done"
  private_data_ready || return 1
  if [ -f "$receipt" ]; then return 0; fi
  if [ -L "$data_dir" ] || { [ -e "$data_dir" ] && [ ! -d "$data_dir" ]; }; then
    setup_error "应用 data 必须是本应用私有目录，不能是链接或其他文件。"
    return 1
  fi
  if [ -d "$data_dir" ] && [ "$(CDPATH='' cd -P -- "$data_dir" && pwd -P)" != "$root/data" ]; then
    setup_error "应用 data 的实际位置不符，拒绝清空。"
    return 1
  fi
  for marker in "$root/app.pid" "$root/app.ready"; do
    pid="$(head -n 1 -- "$marker" 2>/dev/null | tr -d '[:space:]')"
    case "$pid" in ''|*[!0-9]*) continue ;; esac
    if [ "$pid" -gt 1 ] && kill -0 "$pid" 2>/dev/null; then
      setup_error "请先在应用中心停止拍摄档期，再清空应用数据。"
      return 1
    fi
  done
  umask 077
  if ! (set -C; printf 'pending\n' > "$receipt") 2>/dev/null; then
    setup_error "数据初始化正在执行或已有记录，请检查应用状态。"
    return 1
  fi
  # Both absolute paths were resolved and checked above. No supplied path or
  # gallery setting participates in deletion; rm does not follow child links.
  if ! rm -rf -- "$data_dir" || ! mkdir -m 0700 -- "$data_dir"; then
    setup_error "无法清空并重建应用 data，请检查私有目录权限；初始化未标记完成。"
    return 1
  fi
  if ! printf 'done\n' > "$receipt"; then
    setup_error "无法保存初始化完成状态，请检查应用私有目录权限。"
    return 1
  fi
)

setup_error() {
  printf '%s\n' "$1" >&2
  if [ -n "${TRIM_TEMP_LOGFILE:-}" ]; then printf '%s\n' "$1" > "$TRIM_TEMP_LOGFILE"; fi
}
