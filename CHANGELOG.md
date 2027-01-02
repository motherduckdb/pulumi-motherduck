# Changelog

Each release has a notes file under `release-notes/`.

## v0.1.4 (2027-01-02)

A forced replacement or a renamed resource no longer revokes a grant or drops a secure view that the same update created. YAML examples with Python code work when copied. See the [v0.1.4 release notes](release-notes/v0.1.4.md).

## v0.1.3 (2026-12-31)

Adds the `Trigger` resource. A database is no longer replaced when `encrypted` changes between `false` and unset, and a share that loses its filter is detected. Updates the MotherDuck Terraform provider to v0.4.11. See the [v0.1.3 release notes](release-notes/v0.1.3.md).

## v0.1.2 (2026-12-24)

Fixes a role that could not recover from a failed create, long `customTimeouts`, interrupted updates, and the import of Dives. Corrects property names in the documentation. See the [v0.1.2 release notes](release-notes/v0.1.2.md).

## v0.1.1 (2026-12-24)

Flights can follow a GitHub branch or tag, and Flight logs can be searched. Updates the MotherDuck Terraform provider to v0.4.9 and corrects literal values in the documentation. See the [v0.1.1 release notes](release-notes/v0.1.1.md).

## v0.1.0 (2026-12-23)

First version of the MotherDuck provider for Pulumi. It covers every resource and data source of the MotherDuck Terraform provider v0.4.8. See the [v0.1.0 release notes](release-notes/v0.1.0.md).
