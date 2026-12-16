#!/bin/sh
# Builds the x64 MSI with wixl + msitools, or in a throwaway container where they are missing
# (the self-hosted runners have Docker but no sudo). Usage: msi.sh <version> <binary> <out.msi>
set -eu
here=$(cd "$(dirname "$0")" && pwd)
version=$1
bin=$(realpath "$2")
out=$(realpath -m "$3")

if command -v wixl >/dev/null 2>&1 && command -v msibuild >/dev/null 2>&1; then
  cd "$here"
  wixl -a x64 -D Version="$version" -D Binary="$bin" -o "$out" ownship.wxs
  ./msi-path.sh "$out"
  exit 0
fi

mkdir -p "$(dirname "$out")"
docker run --rm \
  -v "$here":/src:ro -v "$(dirname "$bin")":/in:ro -v "$(dirname "$out")":/out \
  ubuntu:24.04 sh -euc '
    apt-get update -qq >/dev/null
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends wixl msitools >/dev/null
    /src/msi.sh "$1" "/in/$2" "/out/$3"
    chown "$4" "/out/$3"
  ' sh "$version" "$(basename "$bin")" "$(basename "$out")" "$(id -u):$(id -g)"
