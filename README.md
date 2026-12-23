# MotherDuck provider for Pulumi

Manage [MotherDuck](https://motherduck.com) with Pulumi in TypeScript, Python,
Go, C#, Java, or YAML: databases, schemas, tables, views, shares, snapshots, secrets,
service accounts, access tokens, roles and grants, Duckling configuration,
Flights, Dives, and Guides.

The provider wraps the
[MotherDuck Terraform provider](https://github.com/motherduckdb/terraform-provider-motherduck)
with the [Pulumi Terraform bridge](https://github.com/pulumi/pulumi-terraform-bridge).
It covers all of its resources and data sources.

> **Status:** not released yet. The packages below are the planned names. To use
> the provider today, [build it from source](https://github.com/motherduckdb/pulumi-motherduck/blob/main/CONTRIBUTING.md#build-and-try-it).

## Install

| Language | Package |
| --- | --- |
| TypeScript and JavaScript | `npm install @motherduck/pulumi` |
| Python | `pip install pulumi-motherduck` |
| Go | `go get github.com/motherduckdb/pulumi-motherduck/sdk` |
| C# | `dotnet add package MotherDuckDB.MotherDuck` |
| Java | `com.motherduck.pulumi:motherduck` on Maven Central |
| YAML | See below |

Pulumi YAML has no package that tells Pulumi where the plugin is. Install the
plugin once on each machine, in the version the program should use:

```shell
pulumi plugin install resource motherduck v0.1.0 \
  --server github://api.github.com/motherduckdb/pulumi-motherduck
```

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
