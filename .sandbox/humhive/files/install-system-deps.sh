#!/bin/sh
# Lifecycle install hook: runs once, as root, when the sandbox is created.
# Installs the system libraries Node and Playwright's Chromium need on the
# agent workload (Debian 13). Names are Playwright's own list for Debian 13
# (`playwright install-deps --dry-run chromium`) minus Xvfb and the extra
# fonts, since the browser runs headless. The install phase's network policy
# opens the Debian mirror for this (see the kit's descriptor); apt checks the
# archive signatures. Safe to re-run.
set -eu

export DEBIAN_FRONTEND=noninteractive

# The workload may list an apt source the install phase doesn't open; the
# packages below come from the Debian mirror, and the install fails if they
# can't be found, so an update error alone isn't fatal.
apt-get update || echo "install-system-deps: apt-get update reported errors; installing anyway" >&2

apt-get install -y --no-install-recommends -o DPkg::Lock::Timeout=120 \
    libatomic1 \
    libasound2t64 libatk-bridge2.0-0t64 libatk1.0-0t64 libcairo2 libcups2t64 \
    libdbus-1-3 libdrm2 libgbm1 libglib2.0-0t64 libnspr4 libnss3 \
    libpango-1.0-0 libx11-6 libxcb1 libxcomposite1 libxdamage1 libxext6 \
    libxfixes3 libxkbcommon0 libxrandr2 \
    fonts-liberation fonts-noto-color-emoji

rm -rf /var/lib/apt/lists/*
