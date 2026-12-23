# Use the provider in production

## Separate environments

Use one stack per environment and take names from the stack configuration, since
the provider does not generate names. Two stacks that use the same MotherDuck
organization need different names.

```shell
pulumi stack init dev
pulumi config set databaseName analytics_dev
pulumi stack init prod
pulumi config set databaseName analytics
```

## Protect data

Replacing a database, or a table whose column types change, deletes its rows.

- Set the `protect` resource option on databases and service accounts. Pulumi then
  refuses to delete or replace them.
- Read the preview. `+-` marks a replacement.
- Let Pulumi manage databases, schemas, shares, and access. Let dbt or your
  pipeline manage tables that it rebuilds.

## Provide credentials

Set `MOTHERDUCK_TOKEN`, and `MOTHERDUCK_ADMIN_TOKEN` when needed, as environment
variables from your secret manager or from
[Pulumi ESC](https://www.pulumi.com/docs/esc/). They then stay out of the state.

Use a token of a service account, not of a person. Objects belong to the account
that creates them.

## Run in CI

```yaml
name: Deploy
on:
  push:
    branches: [main]
jobs:
  deploy:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-node@v7
        with:
          node-version: 24
      - run: npm ci
      - uses: pulumi/actions@v7
        with:
          command: up
          stack-name: prod
        env:
          PULUMI_ACCESS_TOKEN: ${{ secrets.PULUMI_ACCESS_TOKEN }}
          MOTHERDUCK_TOKEN: ${{ secrets.MOTHERDUCK_TOKEN }}
```

Do not use an Alpine image. The plugin needs glibc.

## Find changes made elsewhere

`pulumi up` does not look at MotherDuck before it compares. This command fails
when somebody changed a managed object in the UI or with SQL:

```shell
pulumi preview --refresh --expect-no-changes
```

## Manage more than one account

One program can use several MotherDuck accounts or organizations. Create a
`Provider` for each and pass it in the `provider` resource option.
[Run a workload as a service account](service-accounts.md) has an example.
