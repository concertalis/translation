# Scaffolding Translation

This repository was created as a minimal skeleton: README, LICENSE, AGENTS.md,
CHANGELOG.md, SECURITY.md, .gitignore, go.mod. The full project foundation is applied by
the first task of plan `translation-v1` (wave `foundation`, task `scaffold`).

## The Phillarmonic Go foundation

The scaffold composes Repertoire, common-stubs, Zensical, Zensical Shiki, Drun,
CI workflows and Graphify, and keeps the existing README, CHANGELOG, .gitignore
and go.mod. The foundation files were adapted from the sibling `security`
repository in this checkout.

## Adaptations for Concertalis

1. Translation ships as a library, not a CLI: there is no `cmd/` directory and there are no install or package drun tasks. The `build` task compiles every Go package in every module.
2. `.github/workflows/ci.yml` runs a Linux, macOS and Windows matrix pinned to the latest Go 1.27 patch; the macOS job uses the organization runner choice.
3. The Concertalis rules in `AGENTS.md` stay above the Repertoire-managed Drun and Graphify blocks.
4. The Zensical site covers this component only, and no workflow builds or publishes documentation.
5. `docs/adr/` holds the ADRs. The first ADR is the public contract (`docs/adr/0001-public-contract.md`).
6. Optional modules live in separate folders with their own `go.mod`, so the root module stays dependency-light.
7. Run `xdrun ci` and `graphify update .`, then commit the scaffold as one change.
8. Nothing is pushed, tagged or published without the maintainer's explicit approval.
