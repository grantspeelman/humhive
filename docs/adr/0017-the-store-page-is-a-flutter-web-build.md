# 17. The store page is a Flutter web build embedded in the store

Date: 13 Dec 2026

## Status

Accepted

## Context

BRAINSTORM's frontend is a Flutter desktop app, with a web build for Playwright, a client of the store's one GraphQL API ([ADR 0005](0005-one-graphql-schema-is-the-api-contract.md)). The first build needs a page that lists the apps on the laptop and on the phone, and the phone opens apps from QR codes.

## Decision

A Flutter **web** build, served by the store at its address, so the same page works on the laptop and the phone. It lists the apps with their links and QR codes. The desktop and tray app come later ([D8](../../plans/first-workflow-skeleton.md#decisions)).

The Flutter web build is embedded in the binary with `go:embed`, from `internal/storepage/dist/`. `rake page:build` builds it there; git ignores the directory except a committed `placeholder.txt`, which the build never writes and the store doesn't serve, so `go build` and `go test` work without Flutter and building leaves `git status` clean. A real binary is built with `rake build`, which runs `rake page:build` and then `go build -o bin/humhive ./cmd/humhive`; `humhive install` builds with it ([ADR 0015](0015-humhive-install-sets-up-a-systemd-user-service.md)). A plain `go build` (CI's go job, which has no Flutter) embeds only the placeholder, and that binary answers `/` with a 404 saying to use `rake build`. The build is dart2js on CanvasKit only, with one CanvasKit (the full one, which every browser is told to use, so the tests load what the iPhone loads); the other variants, debug symbols and source maps are left out, so the page adds about 11 MB to the binary (33 MB with everything). Every file is served with its content type from a fixed list, `nosniff`, `Cache-Control: no-cache` and an `ETag` (worked out once per file), so a new build shows on the next load, and every page response forbids framing (`X-Frame-Options: DENY`, `frame-ancestors 'none'`) ([D27](../../plans/first-workflow-skeleton.md#decisions)).

**Chosen over:** a Flutter Linux desktop app; both from the start (D8). Serving a directory beside the binary; content-hashed file names with long caching (D27).

## Consequences

The desktop app with the tray icon, for Linux and Windows and later Mac, comes later from the same Flutter project.

Building the real binary needs Flutter. Flutter has no Linux arm64 SDK (first plan D20), so an arm64 machine can't run the Flutter checks; CI runs them on amd64.

Flutter web draws onto a canvas, so the test build enables Flutter's accessibility layer (semantics) and every control gets a label, for Playwright to find controls by role and name.

Where the page loads its code and fonts from is [ADR 0020](0020-the-store-page-loads-code-and-fonts-only-from-the-store.md).

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D8 and D27; BRAINSTORM.md, decisions table, rows "Frontend" and "Install" (its D27 part).
