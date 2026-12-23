# 9. Hash-based script-src for inline scripts

Date: 9 Dec 2026

## Status

Superseded by [0031](0031-inline-scripts-are-served-as-same-origin-files.md)

## Context

A single-file app needs inline scripts, so the app's CSP has to allow them, while still blocking outside scripts.

## Decision

Hash-based `script-src`, decided 9 Dec 2026: the packager hashes each inline `<script>` (after the HTML parser's CRLF to LF normalisation) in place of `'unsafe-inline'`.

**Chosen over:** `'unsafe-inline'`; adding `'unsafe-hashes'` for `on*=` attributes, which is not worth it ([hash-based script-src](../spike-findings.md#hash-based-script-src)).

## Consequences

All 15 sample apps worked, and it stops handlers injected through `innerHTML` ([Q2 results](../spike-findings.md#hash-based-script-src)).

Apps with `on*=` attributes or `javascript:` URLs would break. None in the sample did; the build skill says to attach handlers in code ([build skill rule 6](../spike-findings.md#build-skill-rules)).

## Source

BRAINSTORM.md, decisions table, row "Inline scripts in apps".
