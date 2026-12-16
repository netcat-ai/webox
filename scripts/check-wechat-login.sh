#!/usr/bin/env bash
set -euo pipefail

image="${1:?Usage: check-wechat-login.sh IMAGE [EXPECTED_VERSION]}"
command -v zbarimg >/dev/null || { echo 'Install zbar-tools on the test host' >&2; exit 1; }

# A fresh anonymous state volume, no published ports and no existing account.
cid="$(docker run --rm -d --shm-size=1g --cap-add=SYS_PTRACE "$image")"
trap 'docker rm -fv "$cid" >/dev/null 2>&1 || true' EXIT
version="$(docker exec "$cid" cat /webox/wechat/.webox-version)"
if [[ -n "${2:-}" && "$version" != "$2" ]]; then
  echo "Expected WeChat $2, found $version in $image" >&2
  exit 1
fi

# The health endpoint also succeeds with a frozen login screen. Keep pixels
# in the pipe and discard decoded data, including any login URL.
for ((attempt=1; attempt<=30; attempt++)); do
  sleep 2
  if docker exec "$cid" ffmpeg -loglevel error -f x11grab -video_size 1280x800 \
      -i :1 -frames:v 1 -f image2pipe -vcodec png - 2>/dev/null |
    zbarimg --quiet --nodbus -Sdisable -Sqrcode.enable - >/dev/null 2>&1; then
    docker exec -u webox "$cid" bash -ec '
      file=/webox/state/home/xwechat_files/all_users/whatsnew.dat
      test "$(stat -c %a "$file")" = 600
      test "$(od -An -tu1 -N1 "$file" | tr -d " ")" = 10
      test "$(od -An -tu1 -j1 -N1 "$file" | tr -d " ")" = "${#1}"
      test "$(wc -c < "$file")" -eq "$((2 + ${#1}))"
      test "$(tail -c +3 "$file")" = "$1"
    ' bash "$version"
    echo "WeChat $version login QR decoded"
    if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
      echo "WeChat $version login QR decoded on $(uname -m)" >> "$GITHUB_STEP_SUMMARY"
    fi
    exit 0
  fi
  [[ "$(docker inspect --format '{{.State.Running}}' "$cid")" == true ]] || break
done

echo "WeChat $version login QR missing. Check client startup, network and Xvfb permissions." >&2
exit 1
