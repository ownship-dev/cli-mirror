#!/bin/sh
# Turns render.mjs's PNGs into a multi-size .ico (the MSI's, and the setup's via winres/).
set -eu
cd "$(dirname "$0")"
convert icon-16.png icon-24.png icon-32.png icon-48.png icon-64.png icon-128.png icon-256.png ownship.ico
rm -f icon-*.png
