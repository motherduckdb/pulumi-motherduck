module motherduck-go

go 1.25.0

require (
	github.com/motherduckdb/pulumi-motherduck/sdk v0.1.0
	github.com/pulumi/pulumi/sdk/v3 v3.282.0
)

// Remove this line outside this repository.
replace github.com/motherduckdb/pulumi-motherduck/sdk => ../../sdk
