#!/usr/bin/env bash
set -euo pipefail

export WEBOX_ROOT="${WEBOX_ROOT:-/webox}"
export DISPLAY="${DISPLAY:-:1}"
export WEBOX_STATE_DIR="${WEBOX_STATE_DIR:-${WEBOX_ROOT}/state}"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-${WEBOX_ROOT}/runtime}"
export WEBOX_XVFB_FBDIR="${WEBOX_XVFB_FBDIR:-${XDG_RUNTIME_DIR}/xvfb}"
export WEBOX_HOME="${WEBOX_HOME:-${WEBOX_STATE_DIR}/home}"
export WEBOX_WX_HOME="${WEBOX_WX_HOME:-${WEBOX_HOME}}"
export HOME="$WEBOX_HOME"
export WECHAT_BIN="${WECHAT_BIN:-${WEBOX_ROOT}/wechat/opt/wechat/wechat}"
export WEBOX_WEAGENT_STATE_DIR="${WEBOX_WEAGENT_STATE_DIR:-${WEBOX_STATE_DIR}/weagent}"

mkdir -p "$WEBOX_ROOT" "$WEBOX_STATE_DIR" "$XDG_RUNTIME_DIR" "$WEBOX_XVFB_FBDIR" "$HOME"
ownership_marker="${WEBOX_STATE_DIR}/.webox-owned-v1"
if [ ! -e "$ownership_marker" ]; then
  chown -R webox:webox "$WEBOX_STATE_DIR" "$XDG_RUNTIME_DIR"
  gosu webox touch "$ownership_marker"
else
  chown webox:webox "$WEBOX_STATE_DIR" "$XDG_RUNTIME_DIR" "$HOME"
fi
chown webox:webox "$WEBOX_XVFB_FBDIR"
chmod 700 "$XDG_RUNTIME_DIR"

"${WEBOX_ROOT}/weagent/bin/webox-identity.sh"

critical_pids=()
critical_names=()

register_critical() {
  critical_names+=("$1")
  critical_pids+=("$2")
}

stop_children() {
  trap - TERM INT EXIT
  for pid in "${critical_pids[@]}"; do
    kill "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
}

terminate() {
  echo "[entrypoint] stopping"
  stop_children
  exit 143
}

wait_critical() {
  trap terminate TERM INT
  trap stop_children EXIT
  while true; do
    set +e
    wait -n
    local status=$?
    set -e
    for i in "${!critical_pids[@]}"; do
      local pid="${critical_pids[$i]}"
      if ! kill -0 "$pid" 2>/dev/null; then
        echo "[entrypoint] critical process exited: ${critical_names[$i]} pid=$pid status=$status" >&2
        stop_children
        exit "$status"
      fi
    done
  done
}

start_display() {
  install -d -m 1777 /tmp/.X11-unix
  # WeChat's MIT-SHM probe creates a private segment. Xvfb needs the same UID
  # to attach without CAP_IPC_OWNER, or the login window can freeze on frame one.
  gosu webox Xvfb "$DISPLAY" -screen 0 "${WEBOX_SCREEN:-1280x800x24}" -fbdir "$WEBOX_XVFB_FBDIR" -nolisten tcp &
  register_critical xvfb "$!"
  sleep 1

  gosu webox openbox &
  register_critical openbox "$!"

  gosu webox x11vnc \
    -display "$DISPLAY" \
    -forever \
    -shared \
    -nopw \
    -noshm \
    -listen 127.0.0.1 \
    -rfbport 5900 &
  register_critical x11vnc "$!"

  websockify --web=/usr/share/novnc 0.0.0.0:6080 127.0.0.1:5900 &
  register_critical novnc "$!"

  local xsettings="${WEBOX_STATE_DIR}/xsettingsd.conf"
  cat > "$xsettings" <<'EOF'
Xft/Antialias 1
Xft/Hinting 1
Xft/HintStyle "hintslight"
Xft/RGBA "rgb"
Xft/DPI 98304
Gtk/FontName "WenQuanYi Micro Hei 10"
EOF
  chown webox:webox "$xsettings"
  gosu webox xsettingsd --config="$xsettings" &
}

start_agent() {
  local agent="${WEBOX_ROOT}/weagent/bin/weagent"
  echo "[entrypoint] starting agent: $agent"
  gosu webox "$agent" &
  register_critical weagent "$!"
}

start_wechat() {
  if [ ! -x "$WECHAT_BIN" ]; then
    echo "[entrypoint] bundled wechat binary is missing: $WECHAT_BIN" >&2
    exit 1
  fi
  if [[ "$WECHAT_BIN" == "$WEBOX_ROOT/wechat/opt/wechat/wechat" ]]; then
    gosu webox "$WEBOX_ROOT/weagent/bin/webox-whatsnew" "$WEBOX_ROOT/wechat/.webox-version" "$HOME" ||
      echo "[entrypoint] could not initialize WeChat release notes" >&2
  fi
  # Crashpad reports are telemetry and must not grow the persistent account volume.
  local crashinfo="${XDG_RUNTIME_DIR}/crashinfo"
  gosu webox mkdir -p "$HOME/.xwechat" "$crashinfo"
  rm -rf "$HOME/.xwechat/crashinfo"
  gosu webox ln -s "$crashinfo" "$HOME/.xwechat/crashinfo"
  echo "[entrypoint] starting wechat"
  gosu webox dbus-run-session -- "$WECHAT_BIN" &
  register_critical wechat "$!"
}

start_display
start_agent
start_wechat
wait_critical
