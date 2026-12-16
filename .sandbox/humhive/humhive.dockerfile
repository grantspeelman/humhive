# syntax=docker/dockerfile:1
# The kit's content: an overlay that sbx adds on top of the agent workload's
# filesystem. Everything goes under /out in the build stage and is copied onto
# scratch, so the overlay carries only what this repo adds, not the builder's
# Debian. The build runs on the builder's network, outside the sandbox policy.
#
# This file started from a Docker Sandboxes kit template; its rules for
# additions, which humhive keeps:
#   • Pin every download: ARG <TOOL>_VERSION plus a SHA-256 for each
#     architecture, checked with sha256sum -c. Take checksums from the
#     project's published checksum file or by downloading and hashing both
#     architectures. Never write a checksum you didn't get that way.
#   • Prefer static binaries. Anything dynamic links against the workload's
#     libraries (Debian 13 on Docker's agent images), so check it runs there.
#   • Install under /out/opt/<tool> or /out/usr/local, with symlinks in
#     /out/usr/local/bin: a mixin can't change the workload's PATH.
#   • One "why" comment per addition.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS base
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl \
 && rm -rf /var/lib/apt/lists/*

# ---- Playwright's browsers: downloaded and checked here, at build time -----
# Its own stage, so the ~320 MB download (about 3 minutes cold) is cached until the script or the
# hash files change, and edits to the kit's other files don't redo it.
# Node and Playwright come from mise (below). Playwright pins no checksums for
# its browsers and mise has no way to download them, so the zips that
# `playwright install chromium` fetches (Chrome for Testing 153.0.8010.12, its
# chrome-headless-shell from the same release, and ffmpeg 1011) are listed with
# their SHA-256 in playwright/browsers-<arch>.sha256, taken by downloading them
# from cdn.playwright.dev on 2026-12-10. `install-browsers.sh fetch` downloads
# each from there on the builder's network (cdn.playwright.dev, which
# redirects to storage.googleapis.com and
# playwright.download.prss.microsoft.com, isn't in the sandbox policy, so
# this can't happen at sandbox start), keeps it only if the hash matches,
# and stores it in the layout Playwright's download host serves
# (builds/cft/..., builds/ffmpeg/...; the ffmpeg path differs from the one in
# the .sha256 file, see the script). The sandbox needs no network for
# them: setup.sh serves these files locally. Bumping Playwright means new
# hashes (`playwright install --dry-run chromium` lists the URLs) and an image
# rebuild.
FROM base AS browsers
ARG TARGETARCH
COPY --chmod=0755 playwright/install-browsers.sh /opt/pw/install-browsers.sh
COPY playwright/browsers-amd64.sha256 playwright/browsers-arm64.sha256 /opt/pw/
RUN case "$TARGETARCH" in \
      amd64|arm64) ;; \
      *) echo "unsupported arch $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && /opt/pw/install-browsers.sh fetch "$TARGETARCH" /out/usr/local/share/sbx-humhive/browser-cache

FROM base AS build
ARG TARGETARCH

# The kit's own scripts: git over HTTPS (install hook), dependency install and
# services (startup hook), the git credential helper, and `pager`.
COPY --chmod=0755 files/ /out/usr/local/libexec/sbx-humhive/

# `pager` on PATH (the script is in files/): Debian's git runs `pager` when
# no pager is set, and Docker's agent workloads have none, so `git branch`
# failed with "cannot run pager".
RUN mkdir -p /out/usr/local/bin \
 && ln -s /usr/local/libexec/sbx-humhive/pager /out/usr/local/bin/pager

# ---- mise: installs agent-apropos, Flutter, Go, lefthook, Node, Playwright -
# and Ruby per mise.toml. None of them is baked in. setup.sh runs `mise install
# --locked` from the workspace, so mise.toml stays the one place their
# versions live, and mise.lock holds their checksums: SHA-256 for agent-apropos
# (its GitHub release), Flutter (storage.googleapis.com, from Flutter's
# releases_linux.json; amd64 only, as there is no Linux arm64 SDK), Go (dl.google.com), lefthook
# (its GitHub release), Node (nodejs.org, the same values as the release's
# SHASUMS256.txt) and Ruby (a precompiled build from github.com/jdx/ruby's
# releases), and, for Playwright, a digest of .mise/locks/npm-playwright/
# whose aube-lock.yaml records the sha512 integrity of every npm tarball.
# mise itself is the release binary, pinned here. Checksums: the release's
# SHASUMS256.txt, https://github.com/jdx/mise/releases/download/v2026.12.2/SHASUMS256.txt
ARG MISE_VERSION=2026.12.2
ARG MISE_SHA256_AMD64=62bd46c1de00bdb9f6907cad40317f0c0f27dd2df0e1633974a9fc6a156fc79d
ARG MISE_SHA256_ARM64=24c87c6acaa19b90ed94acaa7ff4771aec94e0b6d785bb066019b1094a214005
RUN case "$TARGETARCH" in \
      amd64) arch=x64;   sha="$MISE_SHA256_AMD64" ;; \
      arm64) arch=arm64; sha="$MISE_SHA256_ARM64" ;; \
      *) echo "unsupported arch $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --retry 5 -o /tmp/mise.tar.gz \
      "https://github.com/jdx/mise/releases/download/v${MISE_VERSION}/mise-v${MISE_VERSION}-linux-${arch}.tar.gz" \
 && echo "${sha}  /tmp/mise.tar.gz" | sha256sum -c - \
 && mkdir -p /out/usr/local/bin \
 && tar -xzf /tmp/mise.tar.gz -C /tmp mise/bin/mise \
 && install -m 0755 /tmp/mise/bin/mise /out/usr/local/bin/mise \
 && rm -rf /tmp/mise /tmp/mise.tar.gz

# `agent-apropos`, `dart`, `flutter`, `go`, `gofmt`, `lefthook`, `node`,
# `npm`, `npx`, `playwright`, `ruby` and `rake` on PATH: each link runs the tool through
# mise for the current directory (see files/mise-shim), because a mixin
# can't change the workload's PATH. The git hooks' lefthook, gofmt, go and
# dart go through these too. (dart comes with flutter, which mise installs
# on amd64 only; on arm64 those two links say mise doesn't provide them.)
RUN for t in agent-apropos dart flutter go gofmt lefthook node npm npx playwright ruby rake; do \
      ln -s /usr/local/libexec/sbx-humhive/mise-shim "/out/usr/local/bin/$t"; \
    done

# The browser zips from the stage above, and the script (with the hash files)
# that setup.sh uses at start to check them again and install from them. The
# build can't install Playwright itself: it only sees this directory, not the
# repo's mise.toml and mise.lock.
COPY --from=browsers /out/usr/local/share/sbx-humhive/browser-cache/ /out/usr/local/share/sbx-humhive/browser-cache/
COPY playwright/ /out/usr/local/libexec/sbx-humhive/playwright/
RUN chmod 0755 /out/usr/local/libexec/sbx-humhive/playwright/install-browsers.sh

# Release tarballs carry the packer's uid; hand the tree to root, as a
# root-run install would have left it.
RUN chown -R 0:0 /out

FROM scratch
COPY --from=build /out/ /
