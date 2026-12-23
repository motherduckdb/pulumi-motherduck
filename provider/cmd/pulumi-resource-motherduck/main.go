// Command pulumi-resource-motherduck is the MotherDuck Pulumi resource plugin.
package main

import (
	"context"
	_ "embed"
	"os"
	"slices"
	"strings"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"
	"github.com/pulumi/pulumi/sdk/v3/go/common/util/cmdutil"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/provider"
	pulumirpc "github.com/pulumi/pulumi/sdk/v3/proto/go"

	motherduck "github.com/motherduckdb/pulumi-motherduck/provider"
)

//go:embed schema.json
var pulumiSchema []byte

func main() {
	ctx := context.Background()
	// The bridge answers these flags and exits. It has no way to serve a
	// wrapped provider, so everything else is served here.
	if slices.ContainsFunc(os.Args[1:], func(arg string) bool {
		return slices.Contains([]string{"version", "get-provider-info", "help", "h"}, strings.TrimLeft(arg, "-"))
	}) {
		tfbridge.Main(ctx, "motherduck", motherduck.Provider(), tfbridge.ProviderMetadata{PackageSchema: pulumiSchema})
		return
	}
	err := provider.Main("motherduck", func(host *provider.HostClient) (pulumirpc.ResourceProviderServer, error) {
		return motherduck.NewServer(ctx, host, pulumiSchema)
	})
	if err != nil {
		cmdutil.ExitError(err.Error())
	}
}
