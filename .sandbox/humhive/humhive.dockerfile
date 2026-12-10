# syntax=docker/dockerfile:1
# The kit's content: an overlay that sbx adds on top of the agent workload's
# filesystem. Everything goes under /out in the build stage and is copied onto
# scratch, so the overlay carries only what this repo adds, not the builder's
# Debian. The build runs on the builder's network, outside the sandbox policy.
#
# Rules for additions (see the setup-sbx skill):
#   • Pin every download: ARG <TOOL>_VERSION plus a SHA-256 for each
#     architecture, checked with sha256sum -c. Take checksums from the
#     project's published checksum file or by downloading and hashing both
#     architectures. Never write a checksum you didn't get that way.
#   • Prefer static binaries. Anything dynamic links against the workload's
#     libraries (Debian 13 on Docker's agent images), so check it runs there.
#   • Install under /out/opt/<tool> or /out/usr/local, with symlinks in
#     /out/usr/local/bin: a mixin can't change the workload's PATH.
#   • One "why" comment per addition.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS build
ARG TARGETARCH
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
# libatomic1: the build stage runs node (npm ci, the Playwright installer).
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl xz-utils libatomic1 \
 && rm -rf /var/lib/apt/lists/*

# The kit's own scripts: git over HTTPS (install hook), dependency install and
# services (startup hook), the git credential helper, and `pager`.
COPY --chmod=0755 files/ /out/usr/local/libexec/sbx-humhive/

# `pager` on PATH (the script is in files/): Debian's git runs `pager` when
# no pager is set, and Docker's agent workloads have none, so `git branch`
# failed with "cannot run pager".
RUN mkdir -p /out/usr/local/bin \
 && ln -s /usr/local/libexec/sbx-humhive/pager /out/usr/local/bin/pager

# ---- mise: installs Go and lefthook at the versions in mise.toml ----------
# Go and lefthook are not baked in. setup.sh runs `mise install --locked` from
# the workspace, so mise.toml stays the one place their versions live, and
# mise.lock holds their SHA-256 checksums (Go from dl.google.com, lefthook from
# its GitHub release with GitHub attestations).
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

# `go`, `gofmt` and `lefthook` on PATH: each link runs the tool through mise
# for the current directory (see files/mise-shim), because a mixin can't
# change the workload's PATH. Git hooks that call lefthook, gofmt or go go
# through these too.
RUN for t in go gofmt lefthook; do \
      ln -s /usr/local/libexec/sbx-humhive/mise-shim "/out/usr/local/bin/$t"; \
    done

# ---- Node, for the Playwright spike scripts ---------------------------------
# The repo pins no Node, so the overlay does. Node 26 is the current LTS line
# ("Lithium"). Dynamic: needs libatomic1, which the install hook adds. The
# tarball is checked against Node's SHASUMS256.txt,
# https://nodejs.org/dist/v26.13.1/SHASUMS256.txt
ARG NODE_VERSION=26.13.1
ARG NODE_SHA256_AMD64=5c063e46bab0fbc1c17cc445d7ff129cbdcd0471be6ed83b6ab864f8143bc864
ARG NODE_SHA256_ARM64=89e1853138db51e8b82d3e98ba9c0d3f2956a28e5e55ea1b7e12d25aae92d5dd
RUN case "$TARGETARCH" in \
      amd64) arch=x64;   sha="$NODE_SHA256_AMD64" ;; \
      arm64) arch=arm64; sha="$NODE_SHA256_ARM64" ;; \
      *) echo "unsupported arch $TARGETARCH" >&2; exit 1 ;; \
    esac \
 && curl -fsSL --retry 5 -o /tmp/node.tar.xz \
      "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-${arch}.tar.xz" \
 && echo "${sha}  /tmp/node.tar.xz" | sha256sum -c - \
 && mkdir -p /out/opt \
 && tar -xJf /tmp/node.tar.xz -C /out/opt \
 && mv "/out/opt/node-v${NODE_VERSION}-linux-${arch}" "/out/opt/node-${NODE_VERSION}" \
 && rm /tmp/node.tar.xz \
 && for t in node npm npx; do \
      ln -s "/opt/node-${NODE_VERSION}/bin/$t" "/out/usr/local/bin/$t"; \
    done

# ---- Playwright and its Chromium ------------------------------------------
# Playwright 1.63.0 is what the packaging spike's results were recorded with
# (docs/spikes/results). package.json and package-lock.json sit beside this
# file (not in the repo's root); `npm ci` checks every tarball against the
# lockfile's integrity hashes. Installed under /opt/playwright; setup.sh links
# it into the agent's home so `require('playwright')` and the browsers are
# found (~/.node_modules, ~/.cache/ms-playwright).
#
# Playwright pins no checksums for its browsers, so this build downloads them
# itself: playwright/browsers-<arch>.sha256 lists the SHA-256 of each zip that
# `playwright install chromium` fetches (Chrome for Testing 153.0.8010.12, its
# chrome-headless-shell from the same release, and ffmpeg 1011), taken by
# downloading them from cdn.playwright.dev on 2026-12-10. The ffmpeg zip's
# served path differs from the path in the .sha256 file (the
# dbazure/download/playwright/ prefix is stripped; see install-browsers.sh).
# The build checks them, serves them from a throwaway local server and
# points the installer at it (PLAYWRIGHT_DOWNLOAD_HOST), so what gets
# unpacked is exactly what was checked. Bumping Playwright means
# `npm install` to refresh the lockfile, then new browser URLs and hashes
# (`npx playwright install --dry-run chromium` lists the URLs).
COPY playwright/ /tmp/pw/
RUN export PATH="/out/opt/node-${NODE_VERSION}/bin:$PATH" \
 && mkdir -p /out/opt/playwright \
 && cp /tmp/pw/package.json /tmp/pw/package-lock.json /out/opt/playwright/ \
 && (cd /out/opt/playwright && npm ci --ignore-scripts --no-audit --no-fund) \
 && /tmp/pw/install-browsers.sh "$TARGETARCH" /out/opt/playwright /out/opt/playwright-browsers \
 && rm -rf /tmp/pw /root/.npm

# Release tarballs carry the packer's uid; hand the tree to root, as a
# root-run install would have left it.
RUN chown -R 0:0 /out

FROM scratch
COPY --from=build /out/ /
