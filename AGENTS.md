# terraform-provider-pve — agent rules

## Implementation standard: terraform-plugin-framework

All provider code — resources, data sources, provider-defined functions, actions,
ephemeral resources, provider schema, and `gen/` emitted code — is implemented with
`github.com/hashicorp/terraform-plugin-framework` (pinned in `go.mod`).

Deviations — e.g. `terraform-plugin-sdk/v2`, muxed providers, or bypassing Framework
interfaces — require explicit user approval **before any further work occurs**.
Stop, ask, and wait for approval; do not continue the affected task without it.

## Releasing

A release is published only when a `v*` tag is pushed: `.github/workflows/release.yml`
runs GoReleaser on tag pushes and publishes the provider to the Terraform Registry.
A `release: vX.Y.Z` commit on `main` without its tag publishes nothing (v0.4.2 was
missed this way and its changes shipped in v0.4.3).

To release `vX.Y.Z`:

1. Add the `X.Y.Z` entry to `CHANGELOG.md`.
2. Commit on `main` with a signed commit and push `main`. If 1Password refuses to sign
   (`commit.gpgsign = true` uses `op-ssh-sign`), stop and ask the user to unlock it;
   do not push an unsigned release commit.
3. Create the annotated tag and push it (creating the tag locally is not enough):
   `git tag -a vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z`.
4. Confirm the Registry reports it as the latest version:
   `curl -s https://registry.terraform.io/v1/providers/dwhoban/pve/versions | jq -r '.versions[].version' | sort -V | tail -1`
