---
title: MotherDuck Installation & Configuration
meta_desc: Install the MotherDuck provider for Pulumi and configure its credentials.
layout: package
---

## Installation

Go programs use the
[`github.com/motherduckdb/pulumi-motherduck/sdk/go/motherduck`](https://pkg.go.dev/github.com/motherduckdb/pulumi-motherduck/sdk/go/motherduck)
module and need no further setup. In TypeScript, Python, C#, Java, and YAML
projects, Pulumi generates the package from the plugin.

### Supported platforms

| Platform | Requirement |
| --- | --- |
| Linux, amd64 and arm64 | glibc 2.34 or later, for example Debian 12, Ubuntu 22.04, or Amazon Linux 2023 |
| macOS, amd64 and arm64 | macOS 13 or later |
| Windows, amd64 | None |
| Windows, arm64 | Windows 11, which emulates the amd64 plugin. Python programs need the amd64 build of Python, because gRPC has no arm64 package. Go programs need [a setting](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/troubleshooting.md#the-plugin-or-program-does-not-start) |

Alpine Linux is not supported.

### Install the plugin

Run both commands in the project directory:

```shell
pulumi plugin install resource motherduck v0.1.2 \
  --server github://api.github.com/motherduckdb/pulumi-motherduck
pulumi package add motherduck@0.1.2
```

Commit the generated `sdks/` directory. It names the plugin version and its
source, so other machines and CI runners download the plugin on their own.

- For C#, add the `DefaultItemExcludes` line that the second command prints to the
  project file.
- For Java, copy the generated sources and add the two dependencies that the
  second command prints.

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
- `motherduck:attachMode`: `workspace` or `single`. `single` requires `database`
  and is the default when `database` is set. Otherwise the default is `workspace`.
- `motherduck:requestTimeoutSeconds`: REST request timeout, 30 by default.
- `motherduck:customUserAgent`: suffix for the user agent.
