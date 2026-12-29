# miese.gg Specification

The concept of the project and the binding rules for how hub and client work together.

It contains no hub or client code. [Hub](../hub/README.md) and [client](../client/README.md) follow the contracts here
and prove it with the shared test cases.

- [`design/`](./design/README.md) — the [concept](./design/concept.md): goals, architecture, and plans.
- [`protocol/`](./protocol/README.md) — binding wire contracts, schemas, signing rules,
  [compatibility requirements](./protocol/COMPATIBILITY.md), and [test vectors](./protocol/test-vectors/README.md).

## Checking the rules

The checks run in their own Python environment, managed by [uv](https://docs.astral.sh/uv/):

```bash
make setup
make test
```

After changing a rule, change its generator in `protocol/tools/` too, run `make vectors`, and look at what changed in
`protocol/test-vectors/`.
