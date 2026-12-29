# Protocol Compatibility

## Version channels

Three related versions must not be confused:

| Version | Example | Meaning |
|---|---|---|
| Protocol package | `0.1.0-dev.0` | Version of the specifications and vectors in this directory |
| Wire API major | `/api/v1` | Stable REST compatibility boundary once protocol 1.0.0 is released |
| Hub and client release | `0.1.0` | One version for both; they are released together |

The protocol package follows Semantic Versioning. Development pre-releases may change
at any time, because hub and client in this repository change with them. Once `1.0.0` is tagged, the rules below are mandatory.

## Stable compatibility rules

A **patch** release may only:

- Clarify wording without changing required behaviour.
- Correct examples or test-vector metadata without weakening validation.
- Add tests for behaviour already required by the contract.

A **minor** release may:

- Add optional request or response fields.
- Add new endpoints, event types, enum values, or error codes when existing consumers can
  safely ignore them.
- Add new valid/invalid vectors for the existing contract.

A **major** release is required for anything that changes existing interpretation or causes a
conforming previous consumer to reject valid new data, including:

- Adding required fields or removing fields/endpoints.
- Narrowing accepted values or changing defaults.
- Changing canonicalization, domain separators, signature inputs, hash encodings, timestamp
  semantics, or replay rules.
- Changing an existing error's meaning or required authentication behaviour.

New REST and WebSocket majors use new paths such as `/api/v2` and `/ws/v2`. Manifest and
updater schemas use their explicit `manifest_version` and `schema_version` fields.

## Consumer requirements

- Consumers reject malformed input and required-field omissions.
- Consumers ignore unknown optional object fields unless a specific contract forbids them.
- Consumers must not silently ignore unknown enum values when selecting a security-sensitive
  action such as signature verification, key recovery, yanking, or launching an artifact.
- Consumers advertise supported wire versions and fail with an explicit compatibility error
  when no common major exists.
- A version bump alone is not compatibility evidence: shared vectors and cross-implementation
  tests must pass.

## Release checklist

1. Update `VERSION` and the OpenAPI `info.version` consistently.
2. Record the change and consumer impact in the protocol changelog (introduced with the first
   tagged release).
3. Run every valid vector and require every invalid vector to be rejected.
4. Run the compatibility tests in both hub and client.
5. Tag the protocol release only after both implementations have reviewed contract changes.
