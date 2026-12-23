# Design Specifications

This directory contains accepted, human-readable designs for the current system.

Design documents explain how subsystems fit together, which invariants they maintain, and why
implementation details are arranged as they are. They are not a place for brainstorming or for
duplicating machine-readable contracts.

## Authority

- `protocol/` is normative for wire formats, serialization, signatures, validation, and API
  behavior.
- `design/` describes the accepted architecture that uses those contracts.
- `proposals/` describes possible future changes.
- `decisions/` records why significant choices were made.

If these documents disagree, stop and resolve the discrepancy explicitly. Do not silently edit
one document to match an implementation.

## What belongs here

Use a design document for a substantial subsystem or cross-component flow, such as:

- Identity, key rotation, and recovery
- Release publishing and installation
- Hub/client compatibility
- Voicebridge and Mumble synchronization
- Browser sessions
- Knowledge-base revisions

Do not add implementation trivia, API schemas, test vectors, or early ideas here.

## Expected sections

Each design document should include:

1. Summary and status
2. Context and problem
3. Goals and non-goals
4. Architecture and data flow
5. Security, privacy, and trust invariants
6. Failure and recovery behavior
7. Compatibility and migration behavior
8. Links to related protocol contracts, MIPs, ADRs, and tests

Link to protocol schemas and examples instead of copying them.

## Lifecycle

- New designs normally arrive through an accepted MIP or ADR.
- An accepted design describes the current intended system, even if implementation is still in
  progress; its implementation status must be explicit.
- Changes to accepted behavior require a MIP or ADR before editing the design.
- Superseded designs remain in Git history. Replace the current document only when its successor
  is accepted.

## Naming and metadata

Use lowercase filenames such as `identity.md` or `release-installation.md`.

Begin each document with:

---
title: "Design title"
status: Accepted
implementation: "Not started | Partial | Complete"
created: YYYY-MM-DD
updated: YYYY-MM-DD
related_mips: []
related_adrs: []
related_protocol: []
---

There are no subsystem design documents yet. The first should be added when its content is ready
for review, not as an empty placeholder.
