#!/usr/bin/env sh
# Install the ownship CLI on macOS or Linux.
#
#   curl -fsSL https://assets.ownship.dev/install-cli.sh | sh                     # install
#   curl -fsSL https://assets.ownship.dev/install-cli.sh | sh -s -- --uninstall   # remove
#
# Env:
#   VERSION            A specific release (e.g. 1.4.0) or "latest" (default).
#   DEST               Install path. Defaults to /usr/local/bin (falls back to ~/.local/bin
#                      when that isn't writable).
#   OWNSHIP_INSTALL_UI "off" keeps a desktop session in the terminal instead of the window.
#
# Windows: run cli-windows-installer.exe (or the MSI) from the releases page, or use
# `scoop install ownship` once the bucket is published.
set -eu

# Uninstall: remove the ownship binary from wherever it landed (no service/state
# to clean up — that's the agent).
if [ "${1:-}" = "--uninstall" ]; then
  removed=0
  for cand in "${DEST:-}" /usr/local/bin/ownship "$HOME/.local/bin/ownship"; do
    [ -n "$cand" ] && [ -e "$cand" ] || continue
    if [ -w "$(dirname "$cand")" ] || [ "$(id -u)" = 0 ]; then
      rm -f "$cand"
    elif command -v sudo >/dev/null 2>&1; then
      sudo rm -f "$cand"
    else
      echo "need root to remove $cand — re-run as root or install sudo" >&2
      exit 1
    fi
    echo "Removed $cand"
    removed=1
  done
  [ "$removed" = 1 ] || echo "ownship not found in the usual locations."
  exit 0
fi

VERSION="${VERSION:-latest}"
RELEASE_BASE="https://assets.ownship.dev/cli/releases/$VERSION"

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  darwin | linux) ;;
  *) echo "unsupported OS: $os — download the binary manually from the releases page" >&2; exit 1 ;;
esac

arch="$(uname -m)"
case "$arch" in
  x86_64 | amd64) arch="amd64" ;;
  aarch64 | arm64) arch="arm64" ;;
  *) echo "unsupported arch: $arch" >&2; exit 1 ;;
esac

# A desktop session not reached over SSH also shows the steps in an Ownship window; anywhere
# else, if it cannot start, or with OWNSHIP_INSTALL_UI=off, everything stays in the terminal.
UI_RELEASE="https://assets.ownship.dev/cli/releases/latest"
ui_on=""
if [ -t 1 ]; then
  c_brand="$(printf '\033[38;5;105m')"; c_ok="$(printf '\033[32m')"; c_err="$(printf '\033[31m')"
  c_dim="$(printf '\033[2m')"; c_bold="$(printf '\033[1m')"; c_off="$(printf '\033[0m')"
else
  c_brand=""; c_ok=""; c_err=""; c_dim=""; c_bold=""; c_off=""
fi

sha256() { (shasum -a 256 "$1" 2>/dev/null || sha256sum "$1") | awk '{print $1}'; }

want_window() {
  [ "${OWNSHIP_INSTALL_UI:-auto}" != "off" ] || return 1
  [ -z "${SSH_CONNECTION:-}${SSH_CLIENT:-}${SSH_TTY:-}" ] || return 1
  case "$os" in
    linux) [ -n "${DISPLAY:-}" ] ;;
    darwin) [ "$(launchctl managername 2>/dev/null)" = "Aqua" ] ;;
    *) return 1 ;;
  esac
}

# ui_start NAME: fetches and verifies the window, then starts it reading steps from fd 3.
ui_start() {
  want_window || return 0
  ui_dir="$(mktemp -d)" || return 0
  ui_name="cli-installer-ui-${os}-${arch}"
  if ! curl -fsSL "$UI_RELEASE/$ui_name" -o "$ui_dir/ui" 2>/dev/null \
    || ! curl -fsSL "$UI_RELEASE/checksums.txt" -o "$ui_dir/sums" 2>/dev/null \
    || [ "$(awk -v n="$ui_name" '$2 == n {print $1}' "$ui_dir/sums")" != "$(sha256 "$ui_dir/ui")" ]; then
    rm -rf "$ui_dir"; return 0
  fi
  chmod 0755 "$ui_dir/ui"
  if ! "$ui_dir/ui" --probe >/dev/null 2>&1 || ! mkfifo "$ui_dir/steps"; then
    rm -rf "$ui_dir"; return 0
  fi
  "$ui_dir/ui" --name "$1" <"$ui_dir/steps" >/dev/null 2>&1 &
  ui_pid=$!
  exec 3>"$ui_dir/steps"
  # A closed window must not take the install down with it.
  trap '' PIPE
  trap ui_abort EXIT
  ui_on=1
}

ui_send() {
  [ -n "$ui_on" ] || return 0
  printf '%s\t%s\t%s\n' "$1" "$2" "$3" >&3 2>/dev/null || ui_on=""
}

# ui_finish done|fail TITLE SUBTITLE: shows the outcome and waits until it is dismissed.
ui_finish() {
  [ -n "$ui_on" ] || return 0
  ui_send "$1" "$2" "$3"
  ui_on=""
  exec 3>&-
  wait "$ui_pid" 2>/dev/null || true
  rm -rf "$ui_dir"
}

# An unexpected exit closes the pipe; the window then says the terminal has the details.
ui_abort() {
  [ -n "$ui_on" ] || return 0
  ui_on=""
  exec 3>&-
}

step() { printf '  %s●%s %s\n' "$c_brand" "$c_off" "$2"; ui_send busy "$1" "$2"; }

die() {
  printf '  %s✗ %s%s\n' "$c_err" "$1" "$c_off" >&2
  ui_finish "fail" "Something went wrong" "$1"
  exit 1
}

bin="cli-${os}-${arch}"

# Pick a writable install dir without needing sudo when possible.
dest="${DEST:-}"
if [ -z "$dest" ]; then
  if [ -w /usr/local/bin ] || [ "$(id -u)" = "0" ]; then
    dest="/usr/local/bin/ownship"
  else
    dest="$HOME/.local/bin/ownship"
    mkdir -p "$HOME/.local/bin"
  fi
fi

printf '\n  %s%sownship%s %sCLI installer%s\n\n' "$c_bold" "$c_brand" "$c_off" "$c_dim" "$c_off"
ui_start "Ownship CLI"

step "Installing ownship" "Downloading the CLI for $os/$arch…"
tmp="$(mktemp)"
curl -fsSL "$RELEASE_BASE/$bin" -o "$tmp" || die "The download failed. Check your connection and try again."

# Verify against published checksums when available.
step "Installing ownship" "Checking the download against the release checksums…"
if curl -fsSL "$RELEASE_BASE/checksums.txt" -o "${tmp}.sums" 2>/dev/null; then
  want="$(grep "$bin\$" "${tmp}.sums" | awk '{print $1}')"
  got="$(sha256 "$tmp")"
  if [ -n "$want" ] && [ "$want" != "$got" ]; then
    rm -f "$tmp" "${tmp}.sums"
    die "The download did not match its checksum, so nothing was installed."
  fi
fi

step "Installing ownship" "Copying it to $(dirname "$dest")…"
install -m 0755 "$tmp" "$dest" || die "Could not write $dest."
rm -f "$tmp" "${tmp}.sums"

printf '  %s✓%s Installed ownship to %s\n' "$c_ok" "$c_off" "$dest"
next="Open a new terminal and run  ownship login"
case ":$PATH:" in
  *":$(dirname "$dest"):"*) ;;
  *)
    printf '  %snote: add %s to your PATH%s\n' "$c_dim" "$(dirname "$dest")" "$c_off"
    next="Add $(dirname "$dest") to your PATH, then run  ownship login"
    ;;
esac
echo
echo "Get started:"
echo "  ownship login     # paste an API token from Settings → API tokens"
echo "  ownship link <project> && ownship deploy"
ui_finish "done" "ownship is installed" "$next"
