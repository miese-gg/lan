# Architecture Decision Records

An Architecture Decision Record (ADR) documents a significant decision, the context in which it
was made, and its consequences.

ADRs explain **why**. They do not replace proposals or normative protocol contracts.

## When to write an ADR

Write an ADR for decisions that would be expensive or surprising to reverse, such as:

- Repository and protocol ownership boundaries
- Identity and key-rotation models
- Custody or trust-model choices
- Major framework, storage, or deployment choices
- Security trade-offs and accepted limitations
- Superseding a previous architectural decision

Do not use ADRs for routine implementation choices that can be changed without architectural
impact.

## ADR and MIP relationship

- A MIP develops and reviews a proposed change.
- An ADR records an accepted decision and its rationale.
- A large MIP can produce one or more ADRs.
- A small, well-understood decision may be recorded directly as an ADR without a MIP.

## Numbering and status

Use `ADR-0001-short-title.md` with the next available number.

Statuses:

- `Accepted`: the decision is currently in effect.
- `Superseded`: another ADR explicitly replaces it; link the successor in both documents.

ADRs normally enter the repository as Accepted after review. Rejected ideas belong in proposal
history rather than in this directory.

## Required format

Each ADR should contain:

---
adr: 1
title: "Decision title"
status: Accepted
created: YYYY-MM-DD
deciders: []
related_mips: []
supersedes: []
superseded_by: null
---

# ADR-0001: Decision title

## Context

Forces, constraints, assumptions, and the problem requiring a decision.

## Decision

The chosen approach, stated clearly and specifically.

## Alternatives considered

Credible alternatives and why they were not selected.

## Consequences

Positive and negative consequences, including complexity, security, compatibility, migration,
and operational effects.

## Implementation and verification

How the decision is applied and what evidence confirms that it works.

## References

Related MIPs, protocol contracts, designs, research, and discussions.

## Editing rules

- Preserve the original context and reasoning.
- Correct typos, broken links, and factual references without rewriting history.
- Do not reverse an old decision by silently editing it.
- Create a new ADR that supersedes the old one, then update both status links.
- Keep design and protocol documents synchronized with accepted decisions.
