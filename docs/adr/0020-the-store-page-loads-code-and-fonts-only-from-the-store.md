# 20. The store page loads code and fonts only from the store

Date: 15 Dec 2026

## Status

Accepted

## Context

The store page is a Flutter web build embedded in the store ([ADR 0017](0017-the-store-page-is-a-flutter-web-build.md)), opened on the laptop and the phone over the tailnet. By default, a Flutter web build loads CanvasKit (its rendering engine) from Google's CDN, registers a service worker, and fetches fonts for characters its bundled fonts lack from `fonts.gstatic.com`. Apps on the store make no requests to other sites ([ADR 0014](0014-claude-learns-the-rules-from-the-mcp-server-and-one-skill.md)), and the store is a private home for them.

## Decision

Only the store: CanvasKit and the rest are bundled (`flutter build web --no-web-resources-cdn`), never loaded from Google's CDN; only the full `canvaskit/canvaskit.{js,wasm}` ships (about 7 MB of the page's 11 MB). `rake page:build` fails a build that would load CanvasKit from the CDN, build anything but dart2js on CanvasKit, register a service worker, skip the full CanvasKit or leave fallback fonts on Google's servers. No service worker (offline is deferred, first plan D4): `web/flutter_bootstrap.js` loads the page without one. Flutter's fallback fonts point at the store instead of `fonts.gstatic.com`, so characters the bundled Roboto lacks (emoji, other scripts) show as boxes. The Playwright test fails on any request to another host ([D28](../../plans/first-workflow-skeleton.md#decisions)).

**Chosen over:** the CDN, which is Flutter's default.

## Consequences

The page works without reaching Google, and opening it tells no one else that the owner did. The binary carries CanvasKit, most of the page's size.

Emoji and other scripts in app names show as boxes on the store page until the store serves fonts for them.

A Flutter upgrade can change how the build loads its resources; the checks in `rake page:build` (`rakelib/lib/humhive/page_build.rb`) and the Playwright test (`e2e/tests/store-page.spec.ts`) catch a build that would reach another host.

## Source

[The first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D28.
