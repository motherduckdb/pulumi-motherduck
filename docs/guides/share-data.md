# Share data with a role

Publish selected tables to a group of people or applications without copying
data. Access goes to a role, so adding a reader later is one more grant.

It needs `MOTHERDUCK_TOKEN` of an account that owns the database and can manage
roles.

```typescript
import * as motherduck from "@motherduck/pulumi";

const analytics = new motherduck.Database("analytics", { name: "analytics" });

const orders = new motherduck.Table("orders", {
    database: analytics.name,
    schema: "main",
    name: "orders",
    columns: { order_id: "VARCHAR", amount: "DECIMAL(18,2)" },
});

const share = new motherduck.Share("analytics", {
    name: "analytics_share",
    sourceDatabase: analytics.name,
    access: "restricted",
    visibility: "hidden",
    updateMode: "automatic",
    includePatterns: ["main.orders"],
}, { dependsOn: [orders] });

const readers = new motherduck.Role("readers", { name: "analytics_readers" });

new motherduck.ShareGrant("readers", {
    share: share.name,
    username: readers.name,
    granteeType: "role",
});

new motherduck.RoleGrant("bi", {
    roleName: readers.name,
    granteeName: "svc_bi",
    granteeType: "user",
});

export const shareUrl = share.url;
```

```python
import pulumi
import pulumi_motherduck as motherduck

analytics = motherduck.Database("analytics", name="analytics")

orders = motherduck.Table(
    "orders",
    database=analytics.name,
    schema="main",
    name="orders",
    columns={"order_id": "VARCHAR", "amount": "DECIMAL(18,2)"},
)

share = motherduck.Share(
    "analytics",
    name="analytics_share",
    source_database=analytics.name,
    access="restricted",
    visibility="hidden",
    update_mode="automatic",
    include_patterns=["main.orders"],
    opts=pulumi.ResourceOptions(depends_on=[orders]),
)

readers = motherduck.Role("readers", name="analytics_readers")

motherduck.ShareGrant(
    "readers",
    share=share.name,
    username=readers.name,
    grantee_type="role",
)

motherduck.RoleGrant(
    "bi",
    role_name=readers.name,
    grantee_name="svc_bi",
    grantee_type="user",
)

pulumi.export("shareUrl", share.url)
```

## Know before use

- `includePatterns` names tables as text, so `dependsOn` tells Pulumi to create
  them first. Leave the argument out to share the whole database. Filtered shares
  need a Business plan or an active trial.
- The grantee, `svc_bi` here, must already exist or be a resource in the same
  program.
- With `updateMode: "manual"`, new rows are visible to readers only after the
  owner runs `UPDATE SHARE`. Pulumi does not do that.
- The share URL is a Pulumi secret. Read it with
  `pulumi stack output shareUrl --show-secrets`.
- To filter rows or mask columns, add `ShareSecureView`.
