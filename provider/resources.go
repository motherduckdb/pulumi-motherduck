// Package motherduck maps the MotherDuck Terraform provider to Pulumi.
package motherduck

import (
	"path"

	// Allow embedding bridge-metadata.json in the provider.
	_ "embed"

	pfbridge "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge"
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge/tokens"

	"github.com/motherduckdb/terraform-provider-motherduck/shim"

	"github.com/motherduckdb/pulumi-motherduck/provider/pkg/version"
)

const (
	mainPkg = "motherduck"
	mainMod = "index"
)

//go:embed cmd/pulumi-resource-motherduck/bridge-metadata.json
var metadata []byte

// deleteBeforeReplace lists the resources whose identity in MotherDuck is a
// name, a username, or a grant. Pulumi creates a replacement before it deletes
// the original. For these resources the new object would collide with the old
// one, so the original has to go first, which is also the Terraform order.
//
// motherduck_access_token is left out on purpose. Renaming a token issues the
// new one before the old one is revoked, which is what rotation needs.
// motherduck_flight_run is left out because every run is a new object.
var deleteBeforeReplace = []string{
	"motherduck_database",
	"motherduck_dive_grant",
	"motherduck_duckling_config",
	"motherduck_flight_grant",
	"motherduck_guide_grant",
	"motherduck_role",
	"motherduck_role_grant",
	"motherduck_schema",
	"motherduck_secret",
	"motherduck_service_account",
	"motherduck_share",
	"motherduck_share_grant",
	"motherduck_share_secure_view",
	"motherduck_snapshot",
	"motherduck_table",
	"motherduck_trigger",
	"motherduck_view",
}

// omitted lists upstream arguments that Pulumi covers in its own way.
//
// Pulumi records every input, encrypted when it is secret, so the write-only
// arguments would hide a changed credential without keeping it out of the
// state. The params and flightParams inputs detect changes. Timeouts come from
// the customTimeouts resource option, see server.go.
var omitted = map[string][]string{
	"motherduck_database": {"timeouts"},
	"motherduck_secret":   {"flight_params_wo", "params_wo", "params_wo_version"},
	"motherduck_snapshot": {"timeouts"},
}

// Provider returns the Pulumi metadata for the MotherDuck provider.
func Provider() tfbridge.ProviderInfo {
	upstreamLicense := tfbridge.Apache20LicenseType
	docs := newDocsEditor()
	prov := tfbridge.ProviderInfo{
		P:                 pfbridge.ShimProvider(shim.NewProvider(version.Version)),
		Name:              "motherduck",
		Version:           version.Version,
		DisplayName:       "MotherDuck",
		Publisher:         "MotherDuck",
		LogoURL:           "https://raw.githubusercontent.com/motherduckdb/pulumi-motherduck/main/docs/assets/motherduck-logo.svg",
		PluginDownloadURL: "github://api.github.com/motherduckdb/pulumi-motherduck",
		Description:       "A Pulumi package for creating and managing MotherDuck resources.",
		Keywords:          []string{"pulumi", "motherduck", "duckdb", "category/database"},
		License:           "Apache-2.0",
		TFProviderLicense: &upstreamLicense,
		Homepage:          "https://motherduck.com",
		Repository:        "https://github.com/motherduckdb/pulumi-motherduck",
		GitHubOrg:         "motherduckdb",
		MetadataInfo:      tfbridge.NewProviderMetadata(metadata),
		DocRules:          &tfbridge.DocRuleInfo{EditRules: docs.editRules},
		// The token and admin token have no Pulumi default on purpose. The
		// provider reads MOTHERDUCK_TOKEN and MOTHERDUCK_ADMIN_TOKEN itself. A
		// default here would copy them from the environment into the state.
		Config:              map[string]*tfbridge.SchemaInfo{},
		SchemaPostProcessor: docs.postProcess,
		JavaScript: &tfbridge.JavaScriptInfo{
			PackageName:          "@motherduck/pulumi",
			RespectSchemaVersion: true,
		},
		Python: &tfbridge.PythonInfo{
			PackageName:          "pulumi_motherduck",
			RespectSchemaVersion: true,
			PyProject:            struct{ Enabled bool }{true},
		},
		Golang: &tfbridge.GolangInfo{
			ImportBasePath: path.Join(
				"github.com/motherduckdb/pulumi-motherduck/sdk/",
				tfbridge.GetModuleMajorVersion(version.Version),
				"go",
				mainPkg,
			),
			GenerateResourceContainerTypes: true,
			GenerateExtraInputTypes:        true,
			RespectSchemaVersion:           true,
		},
		Java: &tfbridge.JavaInfo{
			// The artifact is com.motherduck.pulumi:motherduck. The pulumi
			// level keeps com.motherduck free for other MotherDuck libraries.
			BasePackage:                     "com.motherduck.pulumi",
			BuildFiles:                      "gradle",
			GradleNexusPublishPluginVersion: "2.0.0",
			Dependencies:                    map[string]string{"com.pulumi:pulumi": "1.41.0"},
		},
		CSharp: &tfbridge.CSharpInfo{
			// The "Pulumi." package prefix is reserved on NuGet.
			RootNamespace:        "MotherDuckDB",
			Namespaces:           map[string]string{mainPkg: "MotherDuck"},
			RespectSchemaVersion: true,
			PackageReferences:    map[string]string{"Pulumi": "3.*"},
		},
	}

	prov.MustComputeTokens(tokens.SingleModule("motherduck_", mainMod, tokens.MakeStandard(mainPkg)))
	for _, name := range deleteBeforeReplace {
		prov.Resources[name].DeleteBeforeReplace = true
	}

	for name, attributes := range omitted {
		fields := map[string]*tfbridge.SchemaInfo{}
		for _, attribute := range attributes {
			fields[attribute] = &tfbridge.SchemaInfo{Omit: true}
		}
		prov.Resources[name].Fields = fields
	}

	// Names stay required, so SetAutonaming is not called. SQL, dbt, and
	// applications refer to these names, and a generated suffix would have to
	// be quoted in every query. Making a name optional later is compatible.
	// Making it required again would not be.
	prov.MustApplyAutoAliases()

	return prov
}
