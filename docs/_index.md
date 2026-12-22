---
title: MotherDuck
meta_desc: Manage MotherDuck databases, shares, access, Flights, and Dives with Pulumi.
layout: package
---

The MotherDuck provider for Pulumi manages databases, schemas, tables, views,
shares, snapshots, secrets, service accounts, access tokens, roles and grants,
Duckling configuration, Flights, Dives, and Guides.

## Example

{{< chooser language "typescript,python,go,csharp,yaml" >}}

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
