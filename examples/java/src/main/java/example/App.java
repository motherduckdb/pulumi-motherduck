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
