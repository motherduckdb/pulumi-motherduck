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

Replacing a table also drops its triggers. When `table` of a `Trigger` is an output
of the `Table` resource, the same update creates the trigger again. MotherDuck does
not drop a table that the `statement` of a trigger uses. Pass such a table to the
`replaceWith` resource option of the trigger, so that Pulumi deletes the trigger
before it replaces the table:

```typescript
new motherduck.Trigger("audit", {
    database: orders.database,
    schema: orders.schema,
    table: orders.name,
    name: "audit",
    event: "insert",
    newTable: "new_rows",
    statement: pulumi.interpolate`INSERT INTO ${log.database}.${log.schema}.${log.name} SELECT * FROM new_rows`,
}, { replaceWith: [log] });
```

Secure views and grants follow a share in the same way. Set `share` to the `name`
output of the `Share`, and they are created again in the same update. With a
literal name, pass the share to `replaceWith`.

The `replacementTrigger` resource option, `pulumi up --target-replace`, and
`pulumi state taint` ignore this order and create the new object first. MotherDuck
rejects it while an object with the same name exists, so set the
`deleteBeforeReplace` resource option as well. When the new object can be created,
as with a grant that is given again, the provider keeps it and skips the delete of
the old one.

Access tokens work the other way around. The new token is created before the old
one is revoked. Token names must be unique among a user's unexpired tokens, so
change `name` whenever another change replaces the token. To keep the name, set
the `deleteBeforeReplace` resource option and accept a gap without a valid token.

## Secrets

- An access token's `token` and a share's `url` are Pulumi secrets, and so are
  secret parameters. Pulumi encrypts them in the state.
- A changed value in `params` or `flightParams` on `Secret` updates the secret.
  The write-only arguments of the Terraform provider, such as `params_wo`, are
  left out. Pulumi records every input, so they would not keep a value out of the
  state, and Pulumi would not notice when it changes.
- Function results are plain values. `getDiveEmbedSession` returns a credential
  in `session`, `rowsJson` can hold sensitive rows, and `githubLink` can identify
  private code. Wrap them with `pulumi.secret()` before exporting them or passing
  them to a resource.

## Failed updates

Sometimes MotherDuck creates an object and a later step of the same operation
fails, such as reading the object back. Pulumi records the object together with
the error. The next `pulumi up` finishes it and does not create a second one. An
update that fails halfway is recorded the same way.

- A `FlightRun` that fails is not recorded. The next update starts a new run.
- Interrupting `pulumi up` once stops the running operation. A `FlightRun` that
  waits for its run is recorded with a warning, and the run continues in
  MotherDuck.
- If the connection drops before MotherDuck returns the ID of a new Flight, Dive,
  or Guide, the provider cannot know whether it exists. Look for it in MotherDuck
  before running the update again, because these names are not unique.

## Changes made outside Pulumi

`pulumi up` compares the program with the state and does not look at MotherDuck
first. Run `pulumi up --refresh`, or `pulumi refresh`, when somebody may have
changed an object in the MotherDuck UI or with SQL.

## Timeouts

`Database` and `Snapshot` support the `customTimeouts` resource option for
`create`, `update`, and `delete`. The default is 30 minutes. Other resources
ignore the option.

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

To take over everything in a Terraform state, see
[Move from the Terraform provider](guides/migrate-from-terraform.md). Do not manage
the same object from Terraform and Pulumi.

## Differences from the Terraform provider

- Resource names drop the `motherduck_` prefix, and data sources become functions.
  `motherduck_role_grant` is `RoleGrant`, and `data.motherduck_database` is
  `getDatabase`. List arguments can be plural, such as `includePatterns`.
- Ephemeral resources are not available. Use `getDiveEmbedSession` for Dive embed
  sessions. Create short-lived tokens with the
  [MotherDuck REST API](https://api.motherduck.com/docs/specs).
- `Database` and `Snapshot` take timeouts from the `customTimeouts` resource
  option instead of a `timeouts` argument.
- `Secret` has no write-only arguments. Use `params` or `flightParams`.
