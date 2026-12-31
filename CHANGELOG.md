# Changelog

## 0.4.4

- The `pve_ceph_install` action now runs `/usr/bin/pveceph install` instead of `/usr/sbin/pveceph install`. `pveceph` is shipped by `pve-manager` in `/usr/bin`, so the old path failed with status 127 (`/usr/sbin/pveceph: No such file or directory`). The SSH guide's sudoers rule uses the new path. When `sudo -n` refuses the command for a non-root SSH user — for example because a copied rule still names `/usr/sbin/pveceph` — the action fails with an error that quotes the exact rule to grant, so sudo on `pveceph` is never widened.

## 0.4.3

- `pve_ceph_osd` now resolves the Ceph-assigned `osdid` after create from the node disk list (`GET /nodes/{node}/disks/list`), matching the disk named in the create task's UPID (`/dev/<dev>`); an id of `-1` is never accepted. Reads also use `/nodes/{node}/disks/list` filtered by `osdid`, because `/ceph/osd/{osdid}` is only a directory index, and the resource is identified by `node`/`osdid`.
- `pve_ceph_pool` reads from `GET /nodes/{node}/ceph/pool/{name}/status`, because `/ceph/pool/{name}` is only a directory index; status-only fields that no request can set are skipped.
- `pve_apt_standard_repository` tells the Ceph release repositories apart. When a node already has another Ceph release configured, a different release's handle reads as `enabled = false`, and enabling it fails with an error that names the configured release and points to `pveceph install --version <release>` or the `pve_ceph_install` action.
- API errors saying `unrecognized pool` are treated as not-found, so a vanished Ceph pool reads as gone.

## 0.4.2

- `pve_cluster` create now waits for the new cluster entry to appear in `GET /cluster/status` before recording state, instead of failing with `entry no longer present` while pmxcfs reconnects after the corosync restart. Reads also require `type=cluster` in addition to the cluster name, so a standalone node whose hostname equals the cluster name no longer reads as the cluster. Refresh and import still treat a missing entry as gone immediately; if the entry does not appear within the two-minute wait, the error explains how to adopt the cluster with `terraform import`.

## 0.4.1

- `pve_cluster` reads the cluster back from `GET /cluster/status` (the entry named `clustername`) instead of `GET /cluster/config`, which is only a directory index: every create failed its read-back with `array response but no result attribute ""` and left the resource tainted. A node without the cluster now reads as gone.

## 0.4.0

- **Breaking:** `pve_node_network` drops `address`, `netmask`, `address6` and `netmask6`; set addresses with `cidr`/`cidr6` only (PVE derives the pair from them). PVE reports `netmask` as a prefix length (`24`) but rejects that form on write, so any update of an interface with an address failed with `400 netmask: invalid format`. Existing state carrying the removed attributes loads unchanged; remove any `lifecycle.ignore_changes` entries that name them.
- API schema refreshed to the latest `apidoc.js` (449 → 481 path families). 13 new types:
  - Resources `pve_multipath_overrides`, `pve_multipath_wwid`; data sources `pve_multipath`, `pve_san_status`, `pve_node_san`, `pve_storage_plugins`, `pve_storage_scan_nvmeof`; action `pve_nvmeof_controller_disconnect`.
  - Data sources `pve_apt_history`, `pve_apt_installed_changelog`, `pve_apt_update_changelogs`, `pve_apt_transaction_changelogs`; action `pve_node_maintenance_set`.
- `pve_vm` data source adds guest-agent `agent_cpustats`, `agent_disks`, `agent_diskstats`, `agent_load`.
- New API parameters picked up across 20 existing types (e.g. `pve_storage` NVMe-oF/multipath options, `pve_sdn_zone` `route`/`dedicated_vrf`/`ct_zone`, `pve_node_network` `vrf`/`ip_forward`, `sync_time_on_resume` on VM start/resume/rollback, `skip_config_check` on migrations).
- `pve_ha_resource_migrate` now exposes its inputs (`sid`, `node`, …); the parser previously dropped parameters declared under a top-level `oneOf`.
- **Breaking:** `pve_storage.authsupported` removed — Proxmox VE dropped the parameter.
- Out of scope: `/nodes/{node}/access-log*`, `/nodes/{node}/apt/termlog` (log streaming).

## 0.3.1

- Fixes the lint failures that blocked the 0.3.0 release build; no behavior change from 0.3.0.

## 0.3.0

- **Breaking:** `pve_node_network` no longer applies (`PUT /nodes/{node}/network`) after create/update/delete; changes stay pending. Commit them with the new `pve_node_network_apply` action (one reload per node) or set the new `apply_on_change = true` to apply after that interface's create/update. Destroy never applies.
- New action `pve_node_network_rollback` discards a node's pending network changes. New guide "Node networking".

## 0.2.2

- `pve_node_network` plans `method` (and new computed `method6`) as a known value derived from config (`static` when `cidr`/`address` [`cidr6`/`address6`] is set, `manual` otherwise; unchanged config keeps the state value) instead of `(known after apply)`. Generic descriptor rule `planFrom`.

## 0.2.1

- `pve_node_config` gains the `acme_domain` block (acmedomain0–5) so DNS-01 plugins can be bound per node.

## 0.2.0 (2026-11-14)

Phases 2–13 — the full declarative surface, **generated from the API schema** ([ROADMAP.md](ROADMAP.md)):

- Generated provider architecture: `go run ./gen` parses the checked-in `apidoc.js` (449 API path families), combines it with the phase mappings (`gen/mapping/`), audits complete coverage (every family used exactly once, out-of-scope families never referenced), and emits `internal/provider/registry.json`, the ROADMAP Appendix A table, and per-type examples. Four generic runtime engines (resource / data source / action / function) interpret the registry — no per-type hand-written provider code.
- 222 types across all phases: inventory data sources (`pve_cluster`, `pve_node*`, `pve_storage_scan_*`, …), guests (`pve_vm`, `pve_container` with clone-at-create, snapshots, and lifecycle/bulk actions), storage & pools (`pve_storage`, `pve_pool`, `pve_file`, …), node system management (`pve_node_network` with PVE staged-apply semantics, singletons for DNS/time/hosts/config, disk management, services, APT, power actions), RBAC (`pve_user`, `pve_api_token` capturing the one-time token value, `pve_acl`, `pve_realm`, …), cluster lifecycle & mappings, data protection (`pve_backup_job`, `pve_replication_job`, HA), scoped firewall (cluster/node/vm/container), SDN, Ceph, and integrations (notification endpoints/matchers, metric servers, ACME, node certificates).
- Provider functions `nextid()` and `schedule_analyze()`; framework actions for all one-shot operations (Terraform ≥ 1.14).
- `terraform import` support for every resource; task-waiting (UPID polling) is built into the engines.
- Client: generic request layer + not-found detection covering PVE's 404/500 "no such …" spellings.
- Client hardening: password authentication routes through the one transport path — a rejected login fails configure-time validation with a typed `Invalid Proxmox VE Credentials` diagnostic (previously the diagnostic was dropped and surfaced later as `Unconfigured Proxmox VE Client`), ticket responses larger than 512 bytes parse correctly, and the ticket fetch is single-flight (a one-time TOTP is no longer at risk from parallel logins). A retried mutation after an expired-ticket 401 now replays its request body (it was silently sent empty), response bodies are size-capped, path parameters are escaped and may not contain `/`/`?`, and `insecure = true` / `ssh.insecure_ignore_host_key = true` emit configure-time warnings. An adversarial review also fixed a managed-refresh regression from the reconcile-mode refactor (unset plain-Optional attributes and undeclared blocks are never adopted into state on refresh) and hardened the generator's apidoc block validation (conflicting default keys across families are an error).
- Attribute wire codec (`internal/provider/attr_codec.go`): one module owns decode/encode/equality between PVE wire values and Terraform values. Fixes: string properties PVE answers as JSON objects (cluster options `migration`) render as sorted property strings instead of drifting silently, and a configured property string describing the same object is kept verbatim; string result attributes store the unquoted value instead of the raw JSON payload; `pve_acme_plugin.data` is now plaintext `KEY=value` lines, base64-encoded by the provider (new `Format` attribute rule); response fields that cannot be decoded into their attribute type now fail the read instead of being skipped.
- Mapping-declared slot-family blocks replace the flat `ide0..3`/`net0..3` attributes, which were accepted but never sent: `pve_vm` gains `disk`, `cdrom` and `network` blocks (with cloud-init addresses on the NIC), `pve_container` gains `rootfs`, `mount_point` and `network`, and `pve_cluster`/`pve_cluster_join` gain `link`. Values are typed fields, computed fields (`volume_id`, `mac_address`) are readable, removed elements are unset via PVE's `delete` parameter, and create-only fields (a disk's storage/size) are rejected with a pointer to the resize/move actions. New `boot_order` list replaces the raw `boot` string. The generator now derives Op params from the final attribute set and audits Attr⇄Params in both directions; that audit also fixed the `pve_vm`/`pve_container` data sources (their required `feature` query parameter was shadowed by the result attribute), `pve_storage`'s `content` filter, and `pve_sdn_status`'s `zone`/`vnet`/`fabric` selectors.
- Optional SSH access (the pattern popularized by bpg/proxmox): provider `ssh { … }` block (agent / private key / password, `node` address overrides, `known_hosts` host-key verification, `PVE_SSH_*` environment variables), used only where the API cannot do the job. New action `pve_ceph_install` (`pveceph install` over SSH, idempotent via an API probe, strict argument validation, `sudo -n` for non-root users with a documented regex sudoers rule) and opt-in `ssh.root_ticket` (mints a `root@pam` ticket on the node for `/nodes/{node}/…` calls so an API token can perform root-only operations). Connections are lazy; commands are argv vectors with every argument single-quoted. Ceph endpoints now explain "binary not installed" and point at `pve_ceph_install`. New guide: "When is SSH required?".
- Live acceptance (Phase 11 SDN): zone/vnet/subnet CRUD, update, import, dry-run, apply action and teardown on an isolated bridge. Fixes: SDN subnets are created by CIDR but addressed as `<zone>-<ip>-<prefix>` — new `EchoName` attribute rule (response field differing from request field), `NoPathParam`, computed path identifiers (`subnet_id`) carried from state on update, filtered-list read on `cidr`; import IDs now split with `SplitN` so components may contain the separator (`vnet/10.0.0.0/24`); constant `type` attributes on vnet/subnet are no longer user-facing; `digest` is no longer a resource attribute anywhere. Phase 8 (cluster create is root@pam-only) and Phase 12 (Ceph packages not installed on the node) suites are written and skip with instructions when their prerequisites are absent.
- `pve_apt_standard_repository` (hand-written resource, one per node + handle) enables and disables standard APT repositories (`enterprise`, `no-subscription`, `test`, `ceph-<release>-<channel>`): enable is `PUT` by handle, disable sets `enabled=0` on the matching `/etc/apt` entries, destroy disables. `pve_apt_repositories` is now a read-only data source (parsed files, errors, infos, `standard_repos`) and no longer a resource; run `terraform state rm` on existing `pve_apt_repositories` resources.
- `pve_apt_repository` (hand-written resource, keyed by node + file path + index) enables or disables any existing APT entry, including non-standard repositories, through `POST /nodes/{node}/apt/repositories`. The PVE API cannot create or delete entries, so the entry must already exist; destroy only removes it from state.
- Live acceptance (Phases 1, 2, 3, 4, 5, 6): container lifecycle/actions/snapshots and the scoped node-system suite included. Additional fixes: empty-string echoes no longer skew imports, container snapshot reads use the filtered-list shape (mirroring QEMU), container `digest` is excluded from state, and `rootfs` normalization is documented (unset in config; PVE materializes the volume path).
- Live acceptance (Phases 1, 2, 3, 5): VM lifecycle/ISO-boot/snapshot-rollback/clone scenarios included. Live testing surfaced and fixed: apidoc defaults PVE rejects (vcpus=0, vmgenid=1), Optional+Computed merges that never converge on PVE's echo-only-set-keys reads (plain Optional now), unknown Optional+Computed resolution from read-backs, indexed slot params (ide[n]/net[n]) exposed as explicit slot attributes, filtered-list reads for snapshots, clone parameter forwarding (name/full; source-id UPID no longer overwrites the new id), and import detection for identity-only state.
- Live acceptance (Phases 1, 2, 5): pool/storage/file-download scenarios included. Live testing surfaced and fixed further engine defects: path-bound attributes duplicated as request parameters (PVE 400), read-backs adopting server defaults into null optional attributes (perpetual drift), import reads now reconstruct state (required-attr-null detection), PVE append-set list params (storage content) modeled as string sets, and per-write conflict tokens (`digest`) excluded from state.
- Live acceptance (Phase 1 + Phase 2): token auth round-trip, invalid-credentials diagnostic, 11 inventory data sources, node-agreement and `nextid()` scenarios against a real node. Live testing surfaced and fixed generator bugs: typeless response properties, apidoc array-quirk responses (raw-JSON result attributes), list elements without schemas, and optional API parameters becoming required provider-function arguments (`nextid()` is zero-arg).
- Verification: `go build`, `go vet`, `golangci-lint`, unit tests throughout — parser invariants (449 families), generator audit, registry schema smoke test over all 222 types, and httptest-backed engine tests for CRUD/task/staged-apply/action/function flows. Live-cluster `TF_ACC` acceptance suites remain to be run against a lab.

## 0.1.0 (not published; included in 0.2.0)

Phase 1 — foundation ([ROADMAP.md](ROADMAP.md)):

- Provider `pve` replaces the HashiCorp scaffold: module `github.com/dwhoban/terraform-provider-pve`, address `registry.terraform.io/dwhoban/pve`.
- Provider configuration with credential resolution: static config > environment variables; API token (`PVE_API_TOKEN`) or username/password + optional TOTP (`PVE_USER`/`PVE_PASSWORD`/`PVE_TOTP`), `api_url`, `insecure`, `ca_cert`, `request_timeout`, and plan-time credential validation (skippable).
- PVE REST client: `/api2/json` envelope handling, typed API errors, TLS options, retry with backoff on idempotent GETs, session-ticket auth with automatic re-authentication.
- Task engine: UPID parsing and polling with timeout, exit-status errors carrying the task log tail.
- New data source: `pve_version`.
