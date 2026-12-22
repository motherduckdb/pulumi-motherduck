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
