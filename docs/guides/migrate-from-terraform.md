# Move from the Terraform provider

Pulumi can take over objects that Terraform created. Nothing is created or
deleted in MotherDuck. The steps below use TypeScript.

## 1. Install the plugin

The Terraform converter needs the plugin to translate resource names:

```shell
pulumi plugin install resource motherduck v0.1.4 \
  --server github://api.github.com/motherduckdb/pulumi-motherduck
```

## 2. Convert the code

Run this in the directory with the Terraform files:

```shell
pulumi convert --from terraform --language typescript --out ../pulumi --generate-only
cd ../pulumi
```

The result uses a package generated from the Terraform provider. Switch it to this
provider:

1. Delete the `sdks` directory, and remove `@pulumi/motherduck` and
   `allowScripts` from `package.json`.
2. Run `pulumi package add motherduck@0.1.4`.
3. In `index.ts`, import from `@motherduck/pulumi` instead of `@pulumi/motherduck`.

In Python, delete `sdks`, remove `sdks/motherduck` from `requirements.txt`, and run
the same command. The import stays the same.

## 3. Import the state

Create a stack, then import every resource from a local copy of the state:

```shell
pulumi stack init prod
terraform -chdir=../terraform state pull > terraform.tfstate
pulumi import --from terraform ./terraform.tfstate --generate-code=false
rm terraform.tfstate
```

The state file can contain secrets, so delete the copy. Imported resources are
protected from deletion. Add `--protect=false` to turn that off.

## 4. Check, then update once

```shell
pulumi preview --diff
```

The preview must not create, replace, or delete anything. If it does, the program
differs from what exists, so fix the program first. Changes that are safe:

- The `query` of a view, because MotherDuck stores SQL in its own formatting.
- The `params` of a secret, because MotherDuck never returns secret values.

Imported resources are protected, but the converted program does not set the
`protect` option. The preview marks that with an open lock. Add the option to databases and
service accounts, and let it go for the rest.

Run `pulumi up` once. It also records the dependencies between resources, which
Pulumi needs before it can delete anything in the right order.

## 5. Retire the Terraform code

Do not run `terraform destroy`. Remove the resources from the Terraform state with
`terraform state rm`, or archive the state. Two tools must not manage the same
object.

## What changes

| Terraform | Pulumi |
| --- | --- |
| `motherduck_role_grant` | `RoleGrant` |
| `data.motherduck_database` | `getDatabase` |
| `include_pattern`, `primary_key` | `includePatterns`, `primaryKeys` |
| `params_wo`, `flight_params_wo` | `params`, `flightParams`, encrypted in the state |
| `timeouts` block | `customTimeouts` resource option |
| `prevent_destroy` | `protect` resource option |
| `create_before_destroy` | The default for access tokens, see [replacements](../behavior.md#replacements-delete-first) |
| `replace_triggered_by` | `replaceWith` resource option with the resource, see [replacements](../behavior.md#replacements-delete-first) |
| Ephemeral resources | Not available, see [the differences](../behavior.md#differences-from-the-terraform-provider) |

Access tokens keep working after an import, but MotherDuck does not return their
value again. If the program uses `token`, change the token's `name` to create a new
one.
