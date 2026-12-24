# Schedule a pipeline and document the data

This program stores S3 credentials in MotherDuck, runs a Python job every
morning as a Flight, and adds a Guide that tells people and agents how to use
the result.

Set the credentials as encrypted configuration first:

```shell
pulumi config set --secret awsAccessKeyId
pulumi config set --secret awsSecretAccessKey
```

```typescript
import * as motherduck from "@motherduck/pulumi";
import * as pulumi from "@pulumi/pulumi";

const config = new pulumi.Config();

new motherduck.Secret("lake", {
    name: "lake_s3",
    type: "s3",
    params: {
        key_id: config.requireSecret("awsAccessKeyId"),
        secret: config.requireSecret("awsSecretAccessKey"),
        region: "us-east-1",
        scope: "s3://example-lake/",
    },
});

const warehouse = new motherduck.Database("warehouse", { name: "warehouse" });

new motherduck.Flight("load-orders", {
    name: "load_orders",
    scheduleCron: "0 6 * * *",
    requirementsTxt: "duckdb",
    config: { TARGET_DATABASE: warehouse.name },
    sourceCode: `import os
import duckdb

connection = duckdb.connect("md:" + os.environ["TARGET_DATABASE"])
connection.sql("""
    CREATE OR REPLACE TABLE orders AS
    SELECT * FROM read_parquet('s3://example-lake/orders/*.parquet')
""")
`,
});

new motherduck.Guide("orders", {
    title: "Orders",
    topic: "Sales",
    description: "How to query orders",
    content: "Use `warehouse.main.orders`. One row per order, refreshed at 06:00 UTC.",
});
```

```python
import pulumi
import pulumi_motherduck as motherduck

config = pulumi.Config()

motherduck.Secret(
    "lake",
    name="lake_s3",
    type="s3",
    params={
        "key_id": config.require_secret("awsAccessKeyId"),
        "secret": config.require_secret("awsSecretAccessKey"),
        "region": "us-east-1",
        "scope": "s3://example-lake/",
    },
)

warehouse = motherduck.Database("warehouse", name="warehouse")

motherduck.Flight(
    "load-orders",
    name="load_orders",
    schedule_cron="0 6 * * *",
    requirements_txt="duckdb",
    config={"TARGET_DATABASE": warehouse.name},
    source_code='''import os
import duckdb

connection = duckdb.connect("md:" + os.environ["TARGET_DATABASE"])
connection.sql("""
    CREATE OR REPLACE TABLE orders AS
    SELECT * FROM read_parquet('s3://example-lake/orders/*.parquet')
""")
''',
)

motherduck.Guide(
    "orders",
    title="Orders",
    topic="Sales",
    description="How to query orders",
    content="Use `warehouse.main.orders`. One row per order, refreshed at 06:00 UTC.",
)
```

## Know before use

- `pulumi up` deploys the Flight and its schedule. It does not run it. Start a run
  from the MotherDuck UI or with SQL.
- For real jobs, keep the Python code in its own file and read it in the program,
  or let MotherDuck read a repository with `FlightFromGithub`.
- Set `link` to `true` on `FlightFromGithub` to follow a branch or tag. Each push
  that changes the folder then updates the Flight without a `pulumi up`. Protect the
  branch first, because the code runs with the credentials of the Flight owner.
- A changed credential in the configuration updates the MotherDuck secret on the
  next `pulumi up`.
- Free plans have no Flight schedules.
