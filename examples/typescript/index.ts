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
