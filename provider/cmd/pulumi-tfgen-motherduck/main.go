// Command pulumi-tfgen-motherduck generates the Pulumi schema and SDKs.
package main

import (
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfgen"

	motherduck "github.com/motherduckdb/pulumi-motherduck/provider"
)

func main() {
	tfgen.Main("motherduck", motherduck.Provider())
}
