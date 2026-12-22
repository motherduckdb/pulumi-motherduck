// Package shim exposes the upstream Terraform provider to the Pulumi bridge.
//
// The upstream constructor lives in an internal package. Go allows an internal
// import only from a path below the parent of internal/, so this module is
// declared under the upstream module path and wired in with a local replace.
package shim

import (
	"runtime/debug"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/provider"

	upstream "github.com/motherduckdb/terraform-provider-motherduck/internal/provider"
)

const upstreamModule = "github.com/motherduckdb/terraform-provider-motherduck"

// NewProvider returns the upstream MotherDuck Terraform provider.
//
// Upstream sends "terraform-provider-motherduck/<version>" as its user agent.
// Appending the Pulumi version keeps the upstream identifier intact and lets
// MotherDuck tell Pulumi traffic from Terraform traffic.
func NewProvider(pulumiVersion string) provider.Provider {
	return upstream.New(UpstreamVersion() + " pulumi-motherduck/" + pulumiVersion)()
}

// UpstreamVersion returns the version of the wrapped Terraform provider that
// is compiled into this binary.
func UpstreamVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, dep := range info.Deps {
		if dep.Path == upstreamModule {
			return strings.TrimPrefix(dep.Version, "v")
		}
	}
	return "unknown"
}
