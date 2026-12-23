# How the provider behaves

## Names are required

Pulumi providers often generate a name with a random suffix. This provider does
not. SQL, dbt, and applications refer to MotherDuck objects by name, so every
`name` is set in the program.

## Replacements delete first

Some changes replace a resource, such as a new type for a table column. Objects
that MotherDuck identifies by name, by username, or by grant are deleted before
the new one is created, because both cannot exist at once.

**Replacing a database or table deletes its data.** Review replacements, shown
as `+-` in `pulumi preview`, before running `pulumi up`. Set the `protect`
resource option on databases and service accounts that hold production data.

Access tokens work the other way around. The new token is created before the old
one is revoked. Token names must be unique among a user's unexpired tokens, so
change `name` whenever another change replaces the token. To keep the name, set
the `deleteBeforeReplace` resource option and accept a gap without a valid token.

## Secrets

- An access token's `token` and a share's `url` are Pulumi secrets, and so are
  secret parameters. Pulumi encrypts them in the state.
- `paramsWo` and `flightParamsWo` on `Secret` are write-only in Terraform. Pulumi
  records every resource input, so these values are stored in the state,
  encrypted, just like `params`. Unlike `params`, a new value alone changes
  nothing. Pulumi reports no changes and MotherDuck keeps the old credential.
  Change `paramsWoVersion` whenever a value changes, or use `params`.
- Function results are plain values. `getDiveEmbedSession` returns a credential
  in `session`, and `rowsJson` can hold sensitive rows. Wrap them with
  `pulumi.secret()` before exporting them or passing them to a resource.

## Failed updates

Occasionally MotherDuck creates an object and a later step of the same operation
fails, such as reading the object back. Terraform keeps such an object in its
state. Pulumi does not record it, so the next `pulumi up` tries to create it again.

- An object identified by name then fails with an "already exists" error. Import
  it, or drop it, and run the update again.
- A Flight, Dive, or Guide can be created twice, because its name is not unique.
  After a failed create, look for a copy in MotherDuck before running the update
  again.

Diagnostics come from the wrapped provider, so some messages name Terraform.

## Functions run during preview

Pulumi calls a function as soon as its arguments are known, which includes
`pulumi preview`. A function that looks up an object created in the same program
by a literal name fails before that object exists. Read the resource's outputs
instead, and use functions for objects that another stack or team owns.

## Import

`pulumi import` takes the same IDs as `terraform import`. Each resource's
reference lists its format:

```shell
pulumi import motherduck:index/schema:Schema mart analytics.mart
```

Add the printed code to the program, then run `pulumi up` once before changing or
destroying anything. Pulumi records dependencies between resources only during an
update. Until then, a destroy can drop a schema before the view inside it, and
fail. For a view, that first update can also show a change in `query`, because
MotherDuck returns SQL in its own formatting.

Do not manage the same object from Terraform and Pulumi.

## Differences from the Terraform provider

- Resource names drop the `motherduck_` prefix, and data sources become functions.
  `motherduck_role_grant` is `RoleGrant`, and `data.motherduck_database` is
  `getDatabase`. List arguments can be plural, such as `includePatterns`.
- Ephemeral resources are not available. Use `getDiveEmbedSession` for Dive embed
  sessions. Create short-lived tokens with the
  [MotherDuck REST API](https://api.motherduck.com/docs/specs).
- Set timeouts with the `timeouts` argument on `Database` and `Snapshot`, not with
  the `customTimeouts` resource option.
