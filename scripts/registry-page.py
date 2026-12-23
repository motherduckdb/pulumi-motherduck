"""Writes docs/_index.md, the Pulumi Registry page.

The structure follows
https://github.com/pulumi/registry/blob/master/docs/overview-page.md. The
programs come from examples/, which CI runs.
"""

import json
import pathlib

ROOT = pathlib.Path(__file__).resolve().parent.parent
VERSION = (ROOT / "VERSION").read_text(encoding="utf-8").strip()
GITHUB = "https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs"

INSTALL = {
    "typescript": """npm:

```bash
npm install @motherduck/pulumi
```

Yarn:

```bash
yarn add @motherduck/pulumi
```

pnpm:

```bash
pnpm add @motherduck/pulumi
```

Bun:

```bash
bun add @motherduck/pulumi
```""",
    "python": """pip:

Add `pulumi-motherduck` to `requirements.txt`, then run:

```bash
pip install -r requirements.txt
```

uv:

```bash
uv add pulumi-motherduck
```

Poetry:

```bash
poetry add pulumi-motherduck
```""",
    "go": """```bash
go get github.com/motherduckdb/pulumi-motherduck/sdk
```""",
    "csharp": """```bash
dotnet add package MotherDuckDB.MotherDuck
```""",
    "java": f"""Maven:

```xml
<dependency>
    <groupId>com.motherduck.pulumi</groupId>
    <artifactId>motherduck</artifactId>
    <version>{VERSION}</version>
</dependency>
```

Gradle:

```groovy
implementation 'com.motherduck.pulumi:motherduck:{VERSION}'
```""",
    "yaml": """```bash
pulumi package add motherduck
```""",
    "hcl": f"""Declare the provider in the program, then run `pulumi install`:

```hcl
terraform {{
  required_providers {{
    motherduck = {{
      source  = "pulumi/motherduck"
      version = "{VERSION}"
    }}
  }}
}}
```

```bash
pulumi install
```""",
}

EXAMPLES = {
    "typescript": "index.ts",
    "python": "__main__.py",
    "go": "main.go",
    "csharp": "Program.cs",
    "java": "src/main/java/example/App.java",
    "yaml": "Pulumi.yaml",
}

CONFIG = {
    "token": "(Optional, Secret): Token for databases, schemas, tables, views, shares, snapshots, secrets, roles, "
    "Flights, Dives, and Guides. These resources need it. Defaults to the `MOTHERDUCK_TOKEN` environment variable.",
    "adminToken": "(Optional, Secret): Token of an organization admin for service accounts, access tokens, and "
    "Duckling configuration. These resources need it. Defaults to the `MOTHERDUCK_ADMIN_TOKEN` environment variable.",
    "apiBaseUrl": "(Optional): Address of the MotherDuck REST API. Defaults to the `MOTHERDUCK_API_BASE_URL` "
    "environment variable, then to `https://api.motherduck.com`.",
    "database": "(Optional): Database to attach when connecting. Required when `attachMode` is `single`.",
    "attachMode": "(Optional): `workspace` attaches every database of the account, `single` attaches only `database`.",
    "requestTimeoutSeconds": "(Optional): Timeout of REST API requests in seconds. Defaults to 30.",
    "customUserAgent": "(Optional): Suffix for the user agent that the provider sends.",
}


def chooser(tabs):
    page = [f'{{{{< chooser language "{",".join(tabs)}" >}}}}']
    for language, content in tabs.items():
        page.append(f"{{{{% choosable language {language} %}}}}\n\n{content}\n\n{{{{% /choosable %}}}}")
    return "\n".join([*page, "{{< /chooser >}}"])


schema = json.loads((ROOT / "provider/cmd/pulumi-resource-motherduck/schema.json").read_text(encoding="utf-8"))
if set(schema["config"]["variables"]) != set(CONFIG):
    raise SystemExit("CONFIG in scripts/registry-page.py does not match the configuration in the schema")

examples = {
    language: f"```{language}\n{(ROOT / 'examples' / language / file).read_text(encoding='utf-8').rstrip()}\n```"
    for language, file in EXAMPLES.items()
}
settings = "\n".join(f"- `{name}` {description}" for name, description in CONFIG.items())

(ROOT / "docs" / "_index.md").write_text(
    f"""---
title: MotherDuck
meta_desc: Use the MotherDuck provider for Pulumi to manage databases, shares, access, Flights, and Dives.
layout: package
---

The MotherDuck provider for Pulumi manages [MotherDuck](https://motherduck.com), the
cloud data warehouse built on DuckDB. It covers databases, schemas, tables, views,
shares, snapshots, secrets, service accounts, access tokens, roles and grants,
Duckling configuration, Flights, Dives, and Guides.

## Installation

{chooser(INSTALL)}

The plugin runs on Linux with glibc 2.34 or later, macOS 13 or later, and Windows.
[Supported platforms]({GITHUB}/installation-configuration.md#supported-platforms) has the details.

## Example Usage

Create an
[access token](https://motherduck.com/docs/key-tasks/authenticating-and-connecting-to-motherduck/authenticating-to-motherduck/)
and configure the program:

```bash
export MOTHERDUCK_TOKEN=<your-token>
pulumi config set databaseName analytics
```

The program creates a database with a schema, a table, and a view:

{chooser(examples)}

## Configuration

{settings}

Prefer the environment variables for both tokens. They then stay out of the Pulumi
state. To store a token in the stack configuration instead, encrypt it:

```bash
pulumi config set --secret motherduck:token <your-token>
```

## Guides

- [Run a workload as a service account]({GITHUB}/guides/service-accounts.md)
- [Share data with a role]({GITHUB}/guides/share-data.md)
- [Schedule a pipeline and document the data]({GITHUB}/guides/pipelines.md)
- [Use the provider in production]({GITHUB}/guides/production.md)
- [Move from the Terraform provider]({GITHUB}/guides/migrate-from-terraform.md)
- [Troubleshooting]({GITHUB}/guides/troubleshooting.md)
- [How the provider behaves]({GITHUB}/behavior.md)
""",
    encoding="utf-8",
)
