# 1. Tailscale built into the store with tsnet

Date: 3 Dec 2026

## Status

Accepted

## Context

The only way to reach the store is over the user's tailnet, so the host has to be on it. The goal is that a user meets the word "Tailscale" once, during setup, and never has to think about it again.

## Decision

Tailscale is built into the store. With Tailscale's Go library (tsnet), the store joins the tailnet itself, so the host needs no separate Tailscale app and setup is one install plus one sign-in. TSLink already works this way.

**Chosen over:** a separate Tailscale app on the host.

## Consequences

More work for us, one less thing for the user. This also gives each app its own HTTPS name (ADR 0002).

The [tsnet spike](../spike-findings.md#tsnet-spike) later showed tsnet runs against Tailscale's test control server inside `go test`, and that on a real tailnet the login is a link and the first certificate took 36.6 s.

## Source

BRAINSTORM.md, decisions table, row "Tailscale on the host"; the decision is also in BRAINSTORM.md, "Making the network parts simple", "Setting up the host" (now in [Architecture](../architecture.md#setting-up-the-host)).
