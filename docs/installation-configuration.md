---
title: MotherDuck Installation & Configuration
meta_desc: Install the MotherDuck provider for Pulumi and configure its credentials.
layout: package
---

## Installation

The provider is available in these languages:

- JavaScript and TypeScript: [`@motherduck/pulumi`](https://www.npmjs.com/package/@motherduck/pulumi)
- Python: [`pulumi-motherduck`](https://pypi.org/project/pulumi-motherduck/)
- Go: [`github.com/motherduckdb/pulumi-motherduck/sdk/go/motherduck`](https://pkg.go.dev/github.com/motherduckdb/pulumi-motherduck/sdk/go/motherduck)
- .NET: [`MotherDuckDB.MotherDuck`](https://www.nuget.org/packages/MotherDuckDB.MotherDuck)
- Java: [`com.motherduck.pulumi:motherduck`](https://central.sonatype.com/artifact/com.motherduck.pulumi/motherduck)

### Supported platforms

| Platform | Requirement |
| --- | --- |
| Linux, amd64 and arm64 | glibc 2.34 or later, for example Debian 12, Ubuntu 22.04, or Amazon Linux 2023 |
| macOS, amd64 and arm64 | macOS 13 or later |
| Windows, amd64 | None |
| Windows, arm64 | Windows 11, which emulates the amd64 plugin. Python programs need the amd64 build of Python, because gRPC has no arm64 package. Go programs need [a setting](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/troubleshooting.md#the-plugin-or-program-does-not-start) |

Alpine Linux is not supported.

### Install the plugin

The language packages download the plugin when it is needed. For Pulumi YAML,
install it once:

```shell
pulumi plugin install resource motherduck v0.1.0 \
  --server github://api.github.com/motherduckdb/pulumi-motherduck
```

## Credentials

Create an [access token](https://motherduck.com/docs/key-tasks/authenticating-and-connecting-to-motherduck/authenticating-to-motherduck/)
and pass it in the environment:

- `MOTHERDUCK_TOKEN` authenticates SQL resources, such as databases and shares.
- `MOTHERDUCK_ADMIN_TOKEN` authenticates service accounts, access tokens, and
  Duckling configuration. It must belong to an organization admin.

Environment variables keep the tokens out of the Pulumi state. To store them in
the stack configuration instead, use `pulumi config set --secret`.

## Configuration

- `motherduck:token` and `motherduck:adminToken`: the credentials above.
- `motherduck:apiBaseUrl`: REST API address, or `MOTHERDUCK_API_BASE_URL`.
- `motherduck:database`: database to attach when connecting.
- `motherduck:attachMode`: `workspace` or `single`. `single` requires `database`.
- `motherduck:requestTimeoutSeconds`: REST request timeout, 30 by default.
- `motherduck:customUserAgent`: suffix for the user agent.
