# 5. One GraphQL schema is the API contract (gqlgen, typed Flutter client)

Date: 3 Dec 2026

## Status

Accepted

## Context

The store is two programs: a Go backend that runs as a background service, and a Flutter app that is only a client of it. Its clients are the MCP server, the store page, a future desktop or phone app, Cucumber and the end-to-end tests.

## Decision

One GraphQL API for every client. They all call the same schema at the same endpoint, and no client gets tailored queries.

- GraphQL server: gqlgen, schema-first. One `schema.graphql` is the contract; Go code is generated from it.
- Typed client: Flutter GraphQL codegen from the same schema, for type checks on both sides of the API.

**Chosen over:** tailored queries for each client; ports and 100% without GraphQL or Flutter (D7).

## Consequences

A change to the API is a change to `schema.graphql`, and both sides are generated from it.

HTML files arrive through the GraphQL multipart upload spec (an `Upload` scalar). Live progress, such as on the checking screen, comes through GraphQL subscriptions, later.

## Source

BRAINSTORM.md, "Libraries" section, rows "GraphQL server" and "Typed client" (now in [Code design](../code-design.md#libraries)); BRAINSTORM.md, "Code design", "Shape" (now in [Code design](../code-design.md#shape)); [the first workflow plan](../../plans/first-workflow-skeleton.md#decisions), D7 (its GraphQL part: one schema for the MCP server and Flutter).
