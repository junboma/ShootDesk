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

setup_error() {
  printf '%s\n' "$1" >&2
  if [ -n "${TRIM_TEMP_LOGFILE:-}" ]; then printf '%s\n' "$1" > "$TRIM_TEMP_LOGFILE"; fi
}
