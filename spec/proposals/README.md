# Miese Improvement Proposals

A Miese Improvement Proposal (MIP) describes a significant proposed change before it becomes
part of the accepted design or normative protocol.

MIPs provide a stable place for motivation, alternatives, compatibility, security, and review.
They are design documents, not implementation approvals by themselves.

## When a MIP is needed

Use a MIP for changes involving:

- Wire protocols, schemas, signatures, or authentication
- Identity, key recovery, ownership, or trust
- Payments, seeding incentives, or treasury governance
- Cross-repository behavior or compatibility
- Security- or privacy-sensitive architecture
- New public features with substantial design trade-offs

A MIP is usually unnecessary for:

- Bug fixes that restore existing specified behavior
- Internal refactoring with no external behavior change
- Documentation corrections and editorial cleanup
- Routine dependency updates

Use an ADR instead when recording a smaller accepted decision that does not need a full proposal.

## Status lifecycle

The normal path is:

Draft → Review → Accepted → Implemented

Additional states:

- `Rejected`: the proposal was considered and rejected.
- `Withdrawn`: the authors stopped pursuing it.
- `Superseded`: another MIP replaces it; include a replacement link.

### Meaning of each state

- **Draft:** incomplete or under active discussion; not approved.
- **Review:** ready for broader technical and product review; not approved.
- **Accepted:** the design direction is approved, but it is not automatically normative.
- **Implemented:** required protocol/design documents, tests, and relevant implementation work
  are complete. Compatibility requirements have been demonstrated.

Accepting a MIP does not change a wire contract. Update `protocol/` and `design/` through the
appropriate reviewed changes before treating the proposal as current system behavior.

## Numbering and filenames

- Assign the next available integer when a proposal enters review.
- Use four digits: `MIP-0001`, `MIP-0002`, and so on.
- Filenames use `MIP-0001-short-title.md`.
- Keep the same filename and number through status changes; Git preserves the history.
- `MIP-0001-template.md` is only a template and does not reserve MIP-0001 for a real proposal.
- Resolve number collisions during review rather than silently renumbering accepted proposals.

## Required review topics

Every MIP must address the topics relevant to its change:

- Motivation and user-visible behavior
- Goals and non-goals
- Backward compatibility and migration
- Security, privacy, and abuse cases
- Failure and recovery behavior
- Alternatives considered
- Test vectors and acceptance criteria
- Implementation and rollout plan
- Open questions

A MIP without enough detail to evaluate these topics should remain in Draft.

## Relationship to other documents

- An accepted MIP may create or update a document in `design/`.
- Significant accepted choices may be summarized in `decisions/`.
- Normative contract changes must update `protocol/`, compatibility documentation, and vectors.
- Implementation issues and pull requests link back to the MIP rather than duplicating it.
