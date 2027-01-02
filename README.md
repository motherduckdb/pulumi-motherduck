# MotherDuck provider for Pulumi

Manage [MotherDuck](https://motherduck.com) with Pulumi in TypeScript, Python,
Go, C#, Java, or YAML: databases, schemas, tables, views, triggers, shares, snapshots, secrets,
service accounts, access tokens, roles and grants, Duckling configuration,
Flights, Dives, and Guides.

The provider wraps the
[MotherDuck Terraform provider](https://github.com/motherduckdb/terraform-provider-motherduck)
with the [Pulumi Terraform bridge](https://github.com/pulumi/pulumi-terraform-bridge).
It covers all of its resources and data sources.

## Install

For Go:

```shell
go get github.com/motherduckdb/pulumi-motherduck/sdk
```

For TypeScript, Python, C#, Java, and YAML, install the plugin, then let Pulumi
generate the package inside the project. Run both commands in the project
directory:

```shell
pulumi plugin install resource motherduck v0.1.4 \
  --server github://api.github.com/motherduckdb/pulumi-motherduck
pulumi package add motherduck@0.1.4
```

Commit the generated `sdks/` directory. Other machines and CI runners then
download the plugin on their own. For C# and Java, follow the steps that
the second command prints. Packages on npm, PyPI, NuGet, and Maven Central are
planned and will use the same import names.

The plugin runs on Linux, macOS, and Windows, on amd64 and arm64. It embeds the
DuckDB client and needs glibc 2.34 or later on Linux, so Alpine images do not
work.

## Use

Set `MOTHERDUCK_TOKEN` in the environment, then declare resources:

```typescript
import * as motherduck from "@motherduck/pulumi";

const database = new motherduck.Database("analytics", { name: "analytics" });

const schema = new motherduck.Schema("mart", {
    database: database.name,
    name: "mart",
});

new motherduck.Table("events", {
    database: database.name,
    schema: schema.name,
    name: "events",
    columns: { id: "BIGINT", payload: "JSON" },
});
```

[`examples/`](https://github.com/motherduckdb/pulumi-motherduck/tree/main/examples) has the same program in every language.

## Configure

| Setting | Environment variable | Purpose |
| --- | --- | --- |
| `motherduck:token` | `MOTHERDUCK_TOKEN` | SQL resources, such as databases, shares, and roles |
| `motherduck:adminToken` | `MOTHERDUCK_ADMIN_TOKEN` | Service accounts, access tokens, and Duckling configuration |
| `motherduck:apiBaseUrl` | `MOTHERDUCK_API_BASE_URL` | REST API address |
| `motherduck:database` | | Database to attach when connecting |
| `motherduck:attachMode` | | `workspace` or `single` |
| `motherduck:requestTimeoutSeconds` | | REST request timeout, 30 by default |
| `motherduck:customUserAgent` | | Suffix for the user agent |

Prefer the environment variables for both tokens. They then stay out of the
Pulumi configuration and state.

## Guides

- [Run a workload as a service account](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/service-accounts.md)
- [Share data with a role](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/share-data.md)
- [Schedule a pipeline and document the data](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/pipelines.md)
- [Use the provider in production](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/production.md)
- [Move from the Terraform provider](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/migrate-from-terraform.md)
- [Troubleshooting](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/troubleshooting.md)

[How the provider behaves](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/behavior.md) covers replacements, imports,
secrets, and the differences from the Terraform provider.

## Contribute

See [CONTRIBUTING.md](https://github.com/motherduckdb/pulumi-motherduck/blob/main/CONTRIBUTING.md). Report vulnerabilities as described in
[SECURITY.md](https://github.com/motherduckdb/pulumi-motherduck/blob/main/SECURITY.md).

Licensed under [Apache 2.0](https://github.com/motherduckdb/pulumi-motherduck/blob/main/LICENSE).
