# Contributing

## How it fits together

| Path | Contents |
| --- | --- |
| `provider/resources.go` | The mapping: package metadata, replacement order, names |
| `provider/server.go` | Wraps the bridge: records failed creates, applies `customTimeouts`, and keeps objects that the same update created |
| `provider/messages.go` | Rewrites error messages and warnings for Pulumi |
| `provider/docs.go` | Rewrites upstream documentation for Pulumi |
| `provider/shim/` | Gives the bridge access to the upstream `internal/` package |
| `provider/cmd/` | The code generator and the plugin. `schema.json` is generated |
| `sdk/` | Generated SDKs. Do not edit by hand |
| `examples/` | One program in every language, previewed in CI. `docs/_index.md` is generated from them |
| `docs/guides/` | Guides. CI previews every complete program in them |
| `test/live/` | The program for the live lifecycle test |

Resource behavior lives in the
[Terraform provider](https://github.com/motherduckdb/terraform-provider-motherduck).
Fix bugs in a resource there. Fix mapping, naming, and packaging here.

## Build and try it

Install [mise](https://mise.jdx.dev), then:

```shell
mise install
make -j4 build
```

To run a program against the build, put `bin/` on the `PATH`, which Pulumi
prefers over a downloaded plugin. The YAML example needs nothing else:

```shell
export PATH="$PWD/bin:$PATH"
cd examples/yaml
pulumi stack init dev
pulumi config set databaseName pulumi_example
pulumi up
```

For the other languages, install the package from `sdk/nodejs/bin`,
`sdk/python/dist`, `sdk/dotnet/bin/Release`, or `sdk/java/build/repository`. `scripts/test-examples.sh` shows
how for each one.

### Windows

DuckDB links statically everywhere except on Windows. The static library for
Windows is built with MinGW, and MotherDuck publishes no extension for that build.
`scripts/package-plugin.sh` links the official `duckdb.dll` instead and ships it
next to the plugin. Run it from Git Bash with `gcc` on the `PATH`, then unpack the
archive from `dist/` into `bin/`.

## Test

| Command | Checks | Credentials |
| --- | --- | --- |
| `make test` | Upstream coverage, secrets, replacement order, wording | None |
| `make lint` | Go lint | None |
| `make check-generated` | The committed schema and SDKs are current | None |
| `make test_examples` | Every example builds and previews | None |
| `make test_docs` | The programs and links in the documentation | None |
| `scripts/check-connection.sh` | The plugin in `bin/` loads the MotherDuck extension and connects | None |
| `make test_live` | Create, update, replace, import, and destroy | `MOTHERDUCK_TOKEN` |

The live test creates a database and a secret with a unique name and removes
them. CI runs it only on request, through the Live test workflow.

## Update the Terraform provider

1. Set the new version of `terraform-provider-motherduck` in
   `provider/shim/go.mod`.
2. Run `go mod tidy` in `provider/shim`, then in `provider`.
3. Run `make generate` and `make test`.
   - A panic about documentation edits means upstream reworded a passage. Update
     `docEdits` in `provider/docs.go`.
   - A failure in `TestMessagesNamePulumi` lists new messages that name Terraform.
     Add the wording to `messageEdits` in `provider/messages.go`.
   - A new resource must be added to `deleteBeforeReplace` in
     `provider/resources.go`, or to `createBeforeDelete` in its test. Use the first
     one when MotherDuck identifies the object by name.
4. Run `make test_live`, and commit the generated files with the change.

## Release

1. Set the version in `VERSION`, run `make generate`, and add
   `release-notes/v<version>.md` and a `CHANGELOG.md` entry. Update the version in
   the install commands of `README.md` and `docs/installation-configuration.md`,
   and the package ranges in `examples/` for a new minor version. Merge to `main`.
2. The Release workflow starts when CI passes on `main`. If the version has no tag
   yet, it builds the plugin for six platforms, tags the commit `v<version>` and
   `sdk/v<version>`, and creates the GitHub release. Do not push the tags by hand.

Merging a new `VERSION` therefore publishes it. Change `VERSION` only in a pull
request that is ready to be released.

Re-run the workflow after a failure. It skips what is already published. To release
an earlier commit on `main`, start the workflow by hand with its full SHA. That is
also how to publish the packages of a version that was tagged while publishing was
off.

Publishing to npm, PyPI, NuGet, and Maven Central is off until the repository variable
`PUBLISH_PACKAGES` is `true`. One-time setup before turning it on:

- Make the repository public. Pulumi downloads the plugin from its releases.
- Register `release.yml` with the `package-registries` environment as a trusted
  publisher for `@motherduck/pulumi`, `pulumi-motherduck`, and
  `MotherDuckDB.MotherDuck`. npm needs a first version published by hand, from
  `sdk/nodejs/bin` after `make build_nodejs`.
- Create the `package-registries` environment and limit it to the
  `main` branch.
- For Maven Central, verify the `com.motherduck` namespace in the
  [Central Portal](https://central.sonatype.com). Add the secrets
  `MAVEN_CENTRAL_USERNAME` and `MAVEN_CENTRAL_PASSWORD` from a portal user token,
  and `MAVEN_SIGNING_KEY` and `MAVEN_SIGNING_PASSWORD` for an ASCII-armored GPG key
  whose public part is on a key server. Add them to the environment.
- Set the repository variable `NUGET_USER` to the NuGet account name.
- After the first publish, change the install steps in `README.md`,
  `docs/installation-configuration.md`, `docs/guides/migrate-from-terraform.md`, and
  `INSTALL` in `scripts/registry-page.py` to the published packages.
