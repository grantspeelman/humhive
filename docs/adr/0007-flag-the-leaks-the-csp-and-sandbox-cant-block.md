# 7. Flag the leaks the CSP and sandbox can't block

Date: 9 Dec 2026

## Status

Accepted

## Context

A strict Content-Security-Policy and the sandboxed frame block every request, load, pop-up and top-page navigation tested in Chromium (three channels could not be observed), and every one on the short list tested in iPhone Safari. But WebRTC and host-name lookups can still get data out, in small pieces (each piece up to about 250 characters), but as many as the app likes, despite the CSP and sandbox ([Q4 results](../spike-findings.md#data-leaks-q4)). Nothing the store can set on the page blocks them: CSP `webrtc 'block'` and `X-DNS-Prefetch-Control: off` both did nothing in Chromium.

## Decision

v1 flags at upload apps that use WebRTC (`RTCPeerConnection` and similar) or the resource hints `dns-prefetch` and `preconnect`, plus `prefetch` and `prerender` as a precaution (`prefetch` was blocked by `default-src`; `prerender` was not tested). The promise says plainly that a deliberately malicious app could still leak data this way. Network-level controls come later.

**Chosen over:** blocking the leaks from the page with CSP `webrtc 'block'` or `X-DNS-Prefetch-Control: off`, which did nothing in Chromium ([Q4 results](../spike-findings.md#data-leaks-q4)); network-level controls now, such as the store's devices resolving only the tailnet and known names, which would apply to all browsing on those devices.

## Consequences

The check catches apps that do this openly, not deliberately hidden code (host names built at run time), and not the other host-name routes (frame navigations, meta refresh, form posts, tapped links), which use no resource hint.

Network-level controls would stop the host-name leak and WebRTC by name, but not WebRTC to an IP address (untested).

Whether the upload check also flags any outside URL in a static app's file, as the Q4 results suggest, is still to decide.

## Source

BRAINSTORM.md, decisions table, row "Leaks the CSP and sandbox cannot block".
