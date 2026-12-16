# Bundled WeChat

Put the official Linux WeChat deb here before building the image:

- `WeChatLinux_x86_64.deb` for amd64
- `WeChatLinux_arm64.deb` for arm64

Download from the official Linux WeChat page:

- https://linux.weixin.qq.com/
- `https://dldir1v6.qq.com/weixin/Universal/Linux/WeChatLinux_x86_64.deb`
- `https://dldir1v6.qq.com/weixin/Universal/Linux/WeChatLinux_arm64.deb`

The container does not download or update WeChat at runtime. Rebuild the image to change the bundled WeChat version.
Local package files are ignored by git.

## Updating and testing

On a native Debian or Ubuntu build host, install `zbar-tools` and run from the
repository root. The download replaces the local deb for the host architecture.

```sh
scripts/download-wechat.sh
docker build -t webox:local .
scripts/check-wechat-login.sh webox:local
```

The check runs a new container with anonymous state and no published ports.
It needs outbound access to WeChat. It verifies that a QR code can be decoded
from the login screen and discards the result. It also checks the release-notes
receipt against the bundled version. Before rollout, verify sign-in, release
notes, message sync and sending with a test account. Keep the previous
image digest for rollback.

Both release workflows fetch the official package and check the bundled version
and login screen before tagging the image. The Docker workflow also tests amd64
and arm64 weekly on the default branch without publishing. A failed check
requires investigating connectivity and client startup as well as rendering.

## Blank login window

In [issue #4](https://github.com/netcat-ai/webox/issues/4), the window opened
but the QR area stayed blank. We reproduced this with 4.1.13.29 on arm64
and on amd64 under Rosetta. On arm64, root Xvfb lacked `CAP_IPC_OWNER`
and could not attach to the client's private SysV shared memory segment
(`shmat` returned `EACCES`). This matches the
[X11 diagnosis in ddm #125](https://github.com/linuxdeepin/ddm/issues/125).
Run Xvfb and WeChat as
`webox` in the same container. This keeps MIT-SHM working without host IPC or
additional capabilities. The agent can return `ok: true` even if the window
has stopped repainting.

## First-login release notes

At image build time, `dpkg-deb -f "$deb" Version` supplies
`/webox/wechat/.webox-version`. Before the bundled client starts,
`webox-whatsnew` reads this file as the `webox` user. It creates or advances
`$HOME/xwechat_files/all_users/whatsnew.dat` in the persisted WeChat home.
Upgrading the package requires no matching version constant in Webox.

The helper accepts four decimal components and compares them numerically.
It preserves equal and newer receipts, including during a rollback. It writes
a temporary file with mode 0600 and renames it into place. A missing package
version, unknown format, symlink in the receipt path under HOME, or write
failure leaves the receipt alone and logs a warning. WeChat still starts.
This does not disable update checks. If release notes appear, close the
window normally in noVNC. Avoid sending Escape to the main window.

### Format verified with Linux WeChat 4.1.13.29

Closing the window on mini produced a 15-byte protobuf with `last_version`
(field 1) and `last_commit_count` (field 2, 269597). The count varies by
build and cannot reliably be derived from a package version. Webox writes
only field 1. The arm64 client parser at `0x55beb24` decoded both the native
receipt and the 11-byte Webox receipt as 4.1.13.29 in offline emulation.

On the official arm64 ELF (SHA-256
`3539690ff31b8b85af3bb84b8f1087edda9ce324db9fdab10f40d7622fba42d9`),
the check at `0x55bf1d8` takes the display path when the file is missing.
The comparison at `0x55bf34c` checks for a newer version and a difference
in the first three components. Offline execution returned true for
4.1.1.8 → 4.1.13.29 and false for the generated receipt, a build-only
increase, or a downgrade. The login QR check cannot verify post-login UI.
