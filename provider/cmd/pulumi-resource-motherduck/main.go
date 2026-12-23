// Command pulumi-resource-motherduck is the MotherDuck Pulumi resource plugin.
package main

import (
	"context"
	_ "embed"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"

	motherduck "github.com/motherduckdb/pulumi-motherduck/provider"
)

//go:embed schema.json
var pulumiSchema []byte

func main() {
	tfbridge.Main(context.Background(), "motherduck", motherduck.Provider(),
		tfbridge.ProviderMetadata{PackageSchema: pulumiSchema})
}
