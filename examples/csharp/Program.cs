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
