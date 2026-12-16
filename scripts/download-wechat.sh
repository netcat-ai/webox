#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../docker/wechat"
arch="$(dpkg --print-architecture)"
case "$arch" in
  amd64) package=WeChatLinux_x86_64.deb ;;
  arm64) package=WeChatLinux_arm64.deb ;;
  *) echo "Unsupported WeChat architecture: $arch" >&2; exit 1 ;;
esac

tmp="$(mktemp .wechat.XXXXXXXX)"
trap 'rm -f "$tmp"' EXIT
curl --fail --location --retry 5 --retry-all-errors --output "$tmp" \
  "https://dldir1v6.qq.com/weixin/Universal/Linux/$package"
test "$(dpkg-deb -f "$tmp" Package)" = wechat
test "$(dpkg-deb -f "$tmp" Architecture)" = "$arch"
version="$(dpkg-deb -f "$tmp" Version)"
dpkg --validate-version "$version"
mv "$tmp" "$package"
echo "WeChat $version ($arch)"
sha256sum "$package"
if [[ -n "${GITHUB_ENV:-}" ]]; then
  echo "WECHAT_VERSION=$version" >> "$GITHUB_ENV"
fi
