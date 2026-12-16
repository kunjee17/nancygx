---
governs:
  paths: []
  shapes: [product]
  verify: ask
---

# Product intent

## Purpose

User requirement: "Main part about Nancy is it has so ergonomic / beutiful api to
work with." This project explores a Go recreation of the Nancy 2.x experience.
The user also requires that it "should not be copy of other go framework."
These are user-provided design goals, not claims derived from the code.

## Scope and sequence

The user approved hello world, then the Rust greetings comparison, then optional
macro-style syntax through Go generation. They asked for "one milestone one branch"
and test coverage before closing each milestone. The milestone definitions remain
the completion criteria; a good-looking example alone does not close them.

## Out of scope and deferred

The current prototype does not claim complete Nancy parity, production hardening
or performance superiority. Full routing, binding, negotiation, views, security,
hosting adapters and diagnostics remain backlog work, as recorded in the research
issues and README. A custom template interpreter or standalone route language has
not been selected. Broader release/support commitments: not recorded.
