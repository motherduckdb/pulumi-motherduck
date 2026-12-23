# Troubleshooting

| Message | Cause | What to do |
| --- | --- | --- |
| `MotherDuck token required` | No SQL token | Set `MOTHERDUCK_TOKEN` |
| `MotherDuck admin token required` | Service accounts, access tokens, and Duckling configuration need a token of an organization admin | Set `MOTHERDUCK_ADMIN_TOKEN` |
| `MotherDuck rejected the SQL token` | The token expired, was revoked, or was copied incorrectly | Create a new token |
| `could not reach MotherDuck from this machine` | A network, proxy, DNS, or TLS problem | Read the end of the message. It names the step that failed. A new token does not help |
| `already exists` | The object is in MotherDuck but not in the state | Import it with the ID from the message, or choose another name |
| `Pulumi recorded it` | MotherDuck created the object and a later step failed | Run `pulumi up` again. It finishes the same object |
| `MotherDuck table changed since planning` | Somebody changed the table outside Pulumi | Run `pulumi refresh`, then `pulumi preview` |
| `database shares linked to it` | A share still uses the database | Set the share's `sourceDatabase` to the database resource's `name` output, so that Pulumi deletes the share first |
| `lacks platform authorization` | The account cannot manage roles | Use a SQL token of an account with that permission. The admin token does not grant it |
| `no resource plugin 'pulumi-resource-motherduck' found` | Pulumi does not know where to download the plugin | [Install the plugin](../installation-configuration.md#install-the-plugin) |

## An object is created too early

Pulumi orders resources by the outputs that they use. A name written as text
creates no order. Use the output, `database: database.name`, instead of
`database: "analytics"`. When a name must be text, as in `includePatterns`, add the
`dependsOn` resource option.

## The plugin or program does not start

- On Alpine Linux, use a Debian or Ubuntu image. The plugin needs glibc 2.34.
- On Windows, keep `duckdb.dll` in the same directory as the plugin.
- On Windows on Arm, `pip install` can take very long or fail while it compiles
  `grpcio`. Use the amd64 build of Python.
- On Windows on Arm, Pulumi 3.283 and earlier crash with `Exception 0xc0000005`
  when they compile a Go program. Set the environment variable
  `PULUMI_GO_USE_RUN` to `1`.
- Behind a firewall, allow `extensions.duckdb.org` and `*.motherduck.com`. The
  plugin downloads the MotherDuck extension on first use.

## Report a problem

Run the failing command with `--logtostderr -v=9 2> pulumi.log`, remove tokens, share
URLs, and state contents, and open an
[issue](https://github.com/motherduckdb/pulumi-motherduck/issues) with the provider
version, the platform, and the smallest program that shows the problem.
