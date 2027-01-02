// Command pulumi-tfgen-motherduck generates the Pulumi schema and SDKs.
package main

import (
	"os"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfgen"
	"github.com/pulumi/pulumi/sdk/v3/go/common/util/cmdutil"

	motherduck "github.com/motherduckdb/pulumi-motherduck/provider"
)

// schemaFile is where the bridge reads the schema for the SDKs.
const schemaFile = "provider/cmd/pulumi-resource-motherduck/schema.json"

func main() {
	tfgen.Main("motherduck", motherduck.Provider())
	if len(os.Args) > 1 && os.Args[1] == "schema" {
		if err := finishSchema(); err != nil {
			cmdutil.ExitError(err.Error())
		}
	}
}

func finishSchema() error {
	generated, err := os.ReadFile(schemaFile)
	if err != nil {
		return err
	}
	finished, err := motherduck.FinishSchema(generated)
	if err != nil {
		return err
	}
	// The file exists, so it keeps its mode.
	return os.WriteFile(schemaFile, finished, 0o600) //nolint:gosec // The path is a constant.
}
