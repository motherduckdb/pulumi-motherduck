# AGENTS.md

Guidance for coding agents. Read `CONTRIBUTING.md` first. It has the layout, the
commands, and the upgrade and release steps.

## Rules

- Never edit `sdk/` or `provider/cmd/pulumi-resource-motherduck/*.json` by hand,
  except `sdk/go.mod`. Change `provider/`, run `make generate`, and commit the
  result.
- Resource behavior belongs in `terraform-provider-motherduck`. Do not
  reimplement or patch it here. `provider/server.go` and `provider/messages.go`
  only close gaps between the bridge and Pulumi: failed creates, timeouts, and
  Terraform wording in messages.
- `provider/shim` must keep its module path under
  `github.com/motherduckdb/terraform-provider-motherduck`. Go rejects the
  `internal/` import otherwise.
- The plugin needs cgo and is built natively on each platform. Do not add
  cross-compilation or `CGO_ENABLED=0`.
- Do not bump DuckDB modules on their own. MotherDuck accepts specific client
  versions, and the Terraform provider pins the right one.
- Do not give `token` or `adminToken` an environment default in the mapping. It
  would copy credentials into the Pulumi state.
- Keep `name` inputs required. Making one optional later is compatible, and the
  reverse is not.

## Before a pull request

Run `make lint test check-generated`, and `make -j4 build test_examples` when the
schema changed. Run `make test_live` after changing replacement order or the
upstream version. Never print tokens or state.

## Writing

Do not use semicolons or em dashes in prose, comments, or messages. Release notes
follow the sections of the Terraform provider's `release-notes/`.
