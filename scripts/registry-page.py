"""Writes docs/_index.md, the Pulumi Registry page, from the tested examples."""

import pathlib

ROOT = pathlib.Path(__file__).resolve().parent.parent
LANGUAGES = [
    ("typescript", "index.ts"),
    ("python", "__main__.py"),
    ("go", "main.go"),
    ("csharp", "Program.cs"),
    ("java", "src/main/java/example/App.java"),
    ("yaml", "Pulumi.yaml"),
]

page = ["""---
title: MotherDuck
meta_desc: Manage MotherDuck databases, shares, access, Flights, and Dives with Pulumi.
layout: package
---

The MotherDuck provider for Pulumi manages databases, schemas, tables, views,
shares, snapshots, secrets, service accounts, access tokens, roles and grants,
Duckling configuration, Flights, Dives, and Guides.

## Example

{{< chooser language "%s" >}}
""" % ",".join(language for language, _ in LANGUAGES)]
for language, file in LANGUAGES:
    program = (ROOT / "examples" / language / file).read_text(encoding="utf-8").rstrip()
    page.append(f"{{{{% choosable language {language} %}}}}\n\n```{language}\n{program}\n```\n\n{{{{% /choosable %}}}}\n")
page.append("""{{< /chooser >}}

## Guides

- [Run a workload as a service account](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/service-accounts.md)
- [Share data with a role](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/share-data.md)
- [Schedule a pipeline and document the data](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/pipelines.md)
- [Use the provider in production](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/production.md)
- [Move from the Terraform provider](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/migrate-from-terraform.md)
- [Troubleshooting](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/troubleshooting.md)
- [How the provider behaves](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/behavior.md)
""")
(ROOT / "docs" / "_index.md").write_text("\n".join(page), encoding="utf-8")
