---
title: MotherDuck
meta_desc: Use the MotherDuck provider for Pulumi to manage databases, shares, access, Flights, and Dives.
layout: package
---

The MotherDuck provider for Pulumi manages [MotherDuck](https://motherduck.com), the
cloud data warehouse built on DuckDB. It covers databases, schemas, tables, views,
triggers, shares, snapshots, secrets, service accounts, access tokens, roles and grants,
Duckling configuration, Flights, Dives, and Guides.

## Installation

{{< chooser language "typescript,python,go,csharp,java,yaml,hcl" >}}
{{% choosable language typescript %}}

Run this in the project directory:

```bash
pulumi package add motherduck/motherduck
```

{{% /choosable %}}
{{% choosable language python %}}

Run this in the project directory:

```bash
pulumi package add motherduck/motherduck
```

{{% /choosable %}}
{{% choosable language go %}}

```bash
go get github.com/motherduckdb/pulumi-motherduck/sdk
```

{{% /choosable %}}
{{% choosable language csharp %}}

Run this in the project directory:

```bash
pulumi package add motherduck/motherduck
```

Add the `DefaultItemExcludes` line that the command prints to the project file.

{{% /choosable %}}
{{% choosable language java %}}

Run this in the project directory:

```bash
pulumi package add motherduck/motherduck
```

Copy the generated sources and add the dependencies as the command prints.

{{% /choosable %}}
{{% choosable language yaml %}}

Run this in the project directory:

```bash
pulumi package add motherduck/motherduck
```

{{% /choosable %}}
{{% choosable language hcl %}}

Install the plugin:

```bash
pulumi plugin install resource motherduck v0.1.4 --server github://api.github.com/motherduckdb/pulumi-motherduck
```

Declare the provider in the program, then run `pulumi install`:

```hcl
terraform {
  required_providers {
    motherduck = {
      source  = "pulumi/motherduck"
      version = "0.1.4"
    }
  }
}
```

```bash
pulumi install
```

{{% /choosable %}}
{{< /chooser >}}

The plugin runs on Linux with glibc 2.34 or later, macOS 13 or later, and Windows.
[Supported platforms](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/installation-configuration.md#supported-platforms) has the details.

## Example Usage

Create an
[access token](https://motherduck.com/docs/key-tasks/authenticating-and-connecting-to-motherduck/authenticating-to-motherduck/)
and configure the program:

```bash
export MOTHERDUCK_TOKEN=<your-token>
pulumi config set databaseName analytics
```

The program creates a database with a schema, a table, and a view:

{{< chooser language "typescript,python,go,csharp,java,yaml" >}}
{{% choosable language typescript %}}

```typescript
import * as motherduck from "@motherduck/pulumi";
import * as pulumi from "@pulumi/pulumi";

// The provider reads MOTHERDUCK_TOKEN from the environment.
const config = new pulumi.Config();

const database = new motherduck.Database("database", {
    name: config.require("databaseName"),
    snapshotRetentionDays: 7,
});

const schema = new motherduck.Schema("schema", {
    database: database.name,
    name: "app",
});

const events = new motherduck.Table("events", {
    database: database.name,
    schema: schema.name,
    name: "events",
    columns: { id: "BIGINT", occurred_at: "TIMESTAMP", payload: "JSON" },
});

new motherduck.View("recent-events", {
    database: database.name,
    schema: schema.name,
    name: "recent_events",
    query: pulumi.interpolate`SELECT id, occurred_at FROM "${database.name}"."${schema.name}"."${events.name}" WHERE occurred_at > now() - INTERVAL 7 DAY`,
});

export const databaseName = database.name;
```

{{% /choosable %}}
{{% choosable language python %}}

```python
import pulumi
import pulumi_motherduck as motherduck

# The provider reads MOTHERDUCK_TOKEN from the environment.
config = pulumi.Config()

database = motherduck.Database(
    "database",
    name=config.require("databaseName"),
    snapshot_retention_days=7,
)

schema = motherduck.Schema("schema", database=database.name, name="app")

events = motherduck.Table(
    "events",
    database=database.name,
    schema=schema.name,
    name="events",
    columns={"id": "BIGINT", "occurred_at": "TIMESTAMP", "payload": "JSON"},
)

motherduck.View(
    "recent-events",
    database=database.name,
    schema=schema.name,
    name="recent_events",
    query=pulumi.Output.format(
        'SELECT id, occurred_at FROM "{0}"."{1}"."{2}" '
        "WHERE occurred_at > now() - INTERVAL 7 DAY",
        database.name,
        schema.name,
        events.name,
    ),
)

pulumi.export("databaseName", database.name)
```

{{% /choosable %}}
{{% choosable language go %}}

```go
package main

import (
	"github.com/motherduckdb/pulumi-motherduck/sdk/go/motherduck"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		// The provider reads MOTHERDUCK_TOKEN from the environment.
		database, err := motherduck.NewDatabase(ctx, "database", &motherduck.DatabaseArgs{
			Name:                  pulumi.String(config.Require(ctx, "databaseName")),
			SnapshotRetentionDays: pulumi.Int(7),
		})
		if err != nil {
			return err
		}
		schema, err := motherduck.NewSchema(ctx, "schema", &motherduck.SchemaArgs{
			Database: database.Name,
			Name:     pulumi.String("app"),
		})
		if err != nil {
			return err
		}
		events, err := motherduck.NewTable(ctx, "events", &motherduck.TableArgs{
			Database: database.Name,
			Schema:   schema.Name,
			Name:     pulumi.String("events"),
			Columns: pulumi.StringMap{
				"id":          pulumi.String("BIGINT"),
				"occurred_at": pulumi.String("TIMESTAMP"),
				"payload":     pulumi.String("JSON"),
			},
		})
		if err != nil {
			return err
		}
		_, err = motherduck.NewView(ctx, "recent-events", &motherduck.ViewArgs{
			Database: database.Name,
			Schema:   schema.Name,
			Name:     pulumi.String("recent_events"),
			Query: pulumi.Sprintf(
				`SELECT id, occurred_at FROM "%s"."%s"."%s" WHERE occurred_at > now() - INTERVAL 7 DAY`,
				database.Name, schema.Name, events.Name,
			),
		})
		if err != nil {
			return err
		}
		ctx.Export("databaseName", database.Name)
		return nil
	})
}
```

{{% /choosable %}}
{{% choosable language csharp %}}

```csharp
using System.Collections.Generic;
using Pulumi;
using MotherDuck = MotherDuckDB.MotherDuck;

return await Deployment.RunAsync(() =>
{
    // The provider reads MOTHERDUCK_TOKEN from the environment.
    var config = new Config();

    var database = new MotherDuck.Database("database", new()
    {
        Name = config.Require("databaseName"),
        SnapshotRetentionDays = 7,
    });

    var schema = new MotherDuck.Schema("schema", new()
    {
        Database = database.Name,
        Name = "app",
    });

    var events = new MotherDuck.Table("events", new()
    {
        Database = database.Name,
        Schema = schema.Name,
        Name = "events",
        Columns =
        {
            { "id", "BIGINT" },
            { "occurred_at", "TIMESTAMP" },
            { "payload", "JSON" },
        },
    });

    _ = new MotherDuck.View("recent-events", new()
    {
        Database = database.Name,
        Schema = schema.Name,
        Name = "recent_events",
        Query = Output.Format(
            $"SELECT id, occurred_at FROM \"{database.Name}\".\"{schema.Name}\".\"{events.Name}\" WHERE occurred_at > now() - INTERVAL 7 DAY"),
    });

    return new Dictionary<string, object?> { ["databaseName"] = database.Name };
});
```

{{% /choosable %}}
{{% choosable language java %}}

```java
package example;

import com.motherduck.pulumi.motherduck.Database;
import com.motherduck.pulumi.motherduck.DatabaseArgs;
import com.motherduck.pulumi.motherduck.Schema;
import com.motherduck.pulumi.motherduck.SchemaArgs;
import com.motherduck.pulumi.motherduck.Table;
import com.motherduck.pulumi.motherduck.TableArgs;
import com.motherduck.pulumi.motherduck.View;
import com.motherduck.pulumi.motherduck.ViewArgs;
import com.pulumi.Context;
import com.pulumi.Pulumi;
import com.pulumi.core.Output;
import java.util.Map;

public class App {
    public static void main(String[] args) {
        Pulumi.run(App::stack);
    }

    static void stack(Context ctx) {
        // The provider reads MOTHERDUCK_TOKEN from the environment.
        var database = new Database("database", DatabaseArgs.builder()
            .name(ctx.config().require("databaseName"))
            .snapshotRetentionDays(7)
            .build());

        var schema = new Schema("schema", SchemaArgs.builder()
            .database(database.name())
            .name("app")
            .build());

        var events = new Table("events", TableArgs.builder()
            .database(database.name())
            .schema(schema.name())
            .name("events")
            .columns(Map.of(
                "id", "BIGINT",
                "occurred_at", "TIMESTAMP",
                "payload", "JSON"))
            .build());

        new View("recent-events", ViewArgs.builder()
            .database(database.name())
            .schema(schema.name())
            .name("recent_events")
            .query(Output.format(
                "SELECT id, occurred_at FROM \"%s\".\"%s\".\"%s\" WHERE occurred_at > now() - INTERVAL 7 DAY",
                database.name(), schema.name(), events.name()))
            .build());

        ctx.export("databaseName", database.name());
    }
}
```

{{% /choosable %}}
{{% choosable language yaml %}}

```yaml
name: motherduck-yaml
description: Create a MotherDuck database, schema, table, and view
runtime: yaml
config:
  databaseName:
    type: string
resources:
  database:
    type: motherduck:Database
    properties:
      name: ${databaseName}
      snapshotRetentionDays: 7
  schema:
    type: motherduck:Schema
    properties:
      database: ${database.name}
      name: app
  events:
    type: motherduck:Table
    properties:
      database: ${database.name}
      schema: ${schema.name}
      name: events
      columns:
        id: BIGINT
        occurred_at: TIMESTAMP
        payload: JSON
  recentEvents:
    type: motherduck:View
    properties:
      database: ${database.name}
      schema: ${schema.name}
      name: recent_events
      query: SELECT id, occurred_at FROM "${database.name}"."${schema.name}"."${events.name}" WHERE occurred_at > now() - INTERVAL 7 DAY
outputs:
  databaseName: ${database.name}
```

{{% /choosable %}}
{{< /chooser >}}

## Configuration

- `token` (Optional, Secret): Token for databases, schemas, tables, views, shares, snapshots, secrets, roles, Flights, Dives, and Guides. These resources need it. Defaults to the `MOTHERDUCK_TOKEN` environment variable.
- `adminToken` (Optional, Secret): Token of an organization admin for service accounts, access tokens, and Duckling configuration. These resources need it. Defaults to the `MOTHERDUCK_ADMIN_TOKEN` environment variable.
- `apiBaseUrl` (Optional): Address of the MotherDuck REST API. Defaults to the `MOTHERDUCK_API_BASE_URL` environment variable, then to `https://api.motherduck.com`.
- `database` (Optional): Database to attach when connecting. Required when `attachMode` is `single`.
- `attachMode` (Optional): `workspace` attaches every database of the account, `single` attaches only `database`.
- `requestTimeoutSeconds` (Optional): Timeout of REST API requests in seconds. Defaults to 30.
- `customUserAgent` (Optional): Suffix for the user agent that the provider sends.

Prefer the environment variables for both tokens. They then stay out of the Pulumi
state. To store a token in the stack configuration instead, encrypt it:

```bash
pulumi config set --secret motherduck:token <your-token>
```

## Guides

- [Run a workload as a service account](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/service-accounts.md)
- [Share data with a role](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/share-data.md)
- [Schedule a pipeline and document the data](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/pipelines.md)
- [Use the provider in production](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/production.md)
- [Move from the Terraform provider](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/migrate-from-terraform.md)
- [Troubleshooting](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/guides/troubleshooting.md)
- [How the provider behaves](https://github.com/motherduckdb/pulumi-motherduck/blob/main/docs/behavior.md)
