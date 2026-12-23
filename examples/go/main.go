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
