# Run a workload as a service account

Give each pipeline or application its own account, token, and compute. This
program creates all three, then uses the new token to create a database that the
service account owns.

It needs `MOTHERDUCK_ADMIN_TOKEN`, a read-write token of an organization admin.

```typescript
import * as motherduck from "@motherduck/pulumi";
import * as pulumi from "@pulumi/pulumi";

const account = new motherduck.ServiceAccount("ingest", {
    username: "svc_ingest",
    description: "Nightly ingestion",
}, { protect: true });

new motherduck.DucklingConfig("ingest", {
    username: account.username,
    readWriteInstanceSize: "pulse",
    readScalingInstanceSize: "pulse",
    readScalingFlockSize: 1,
});

const token = new motherduck.AccessToken("ingest", {
    username: account.username,
    name: "ingest_2027_01",
    tokenType: "read_write",
});

// Everything created with this provider belongs to the service account.
const asIngest = new motherduck.Provider("as-ingest", { token: token.token });

const landing = new motherduck.Database("landing", {
    name: "landing",
}, { provider: asIngest, protect: true });

export const database = landing.name;
export const ingestToken = pulumi.secret(token.token);
```

```python
import pulumi
import pulumi_motherduck as motherduck

account = motherduck.ServiceAccount(
    "ingest",
    username="svc_ingest",
    description="Nightly ingestion",
    opts=pulumi.ResourceOptions(protect=True),
)

motherduck.DucklingConfig(
    "ingest",
    username=account.username,
    read_write_instance_size="pulse",
    read_scaling_instance_size="pulse",
    read_scaling_flock_size=1,
)

token = motherduck.AccessToken(
    "ingest",
    username=account.username,
    name="ingest_2027_01",
    token_type="read_write",
)

# Everything created with this provider belongs to the service account.
as_ingest = motherduck.Provider("as-ingest", token=token.token)

landing = motherduck.Database(
    "landing",
    name="landing",
    opts=pulumi.ResourceOptions(provider=as_ingest, protect=True),
)

pulumi.export("database", landing.name)
pulumi.export("ingestToken", pulumi.Output.secret(token.token))
```

## Rotate the token

Change the token's `name`, for example to `ingest_2027_02`, and run `pulumi up`.
Pulumi creates the new token, points the provider at it, and then revokes the old
one. The database is not touched.

## Know before use

- Deleting a service account deletes the databases it owns. `protect` stops
  Pulumi from doing that by accident.
- Pulumi stores the token in the state, encrypted. It needs the value to connect
  as the service account later.
- `description` is set only when the account is created and cannot change later.
- Free and Lite organizations can have two service accounts.
