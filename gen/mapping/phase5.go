// Copyright dwhoban 2026
// SPDX-License-Identifier: MPL-2.0

package mapping

// Phase5 — storage & pools: cluster storage configuration, resource pools,
// and storage content (files/volumes) with their one-shot operations.
var Phase5 = []Type{
	{
		Type: "pve_storage", Kind: "resource", Phase: 5,
		Summary: "Cluster storage configuration (any backend: dir, nfs, cifs, zfs, lvm, ceph, pbs, …).",
		Create:  &Endpoint{Path: "/storage"},
		Read:    &Endpoint{Path: "/storage/{storage}"},
		Update:  &Endpoint{Path: "/storage/{storage}"},
		Delete:  &Endpoint{Path: "/storage/{storage}"},
		Attrs: []AttrRule{
			{Name: "storage", ForceNew: true},
			// PVE stores content lists as append sets in storage.cfg:
			// model as a string set so equality is order-insensitive.
			{Name: "content", Type: "set", Elem: "string"},
			// digest is a per-write conflict token: it changes on every
			// write and has no declarative meaning.
			{Name: "digest", Skip: true},
		},
	},
	{
		Type: "pve_storage", Kind: "data_source", Phase: 5,
		Summary: "All cluster storages; optionally the content overview of one storage on one node.",
		Reads: []*Endpoint{
			{Path: "/storage", ResultName: "storages"},
			{Path: "/nodes/{node}/storage/{storage}/content", ResultName: "volumes", SkipIfMissingParam: true},
		},
		Attrs: []AttrRule{
			{Name: "node", Required: BoolPtr(false), Optional: BoolPtr(true)},
			{Name: "storage", Required: BoolPtr(false), Optional: BoolPtr(true)},
		},
	},
	{
		Type: "pve_pool", Kind: "resource", Phase: 5,
		Summary: "Resource pool (grouping of guests and storages; members are computed).",
		Create:  &Endpoint{Path: "/pools"},
		Read:    &Endpoint{Path: "/pools/{poolid}"},
		Update:  &Endpoint{Path: "/pools/{poolid}"},
		Delete:  &Endpoint{Path: "/pools/{poolid}"},
		Attrs: []AttrRule{
			{Name: "poolid", ForceNew: true},
		},
	},
	{
		Type: "pve_file", Kind: "resource", Phase: 5,
		Summary: "Storage content volume/file: created empty or by name on a node's storage, attributes updated, deleted by volume id.",
		Create:  &Endpoint{Path: "/nodes/{node}/storage/{storage}/content"},
		Read:    &Endpoint{Path: "/nodes/{node}/storage/{storage}/content/{volume}"},
		Update:  &Endpoint{Path: "/nodes/{node}/storage/{storage}/content/{volume}"},
		Delete:  &Endpoint{Path: "/nodes/{node}/storage/{storage}/content/{volume}"},
		Attrs: []AttrRule{
			// Create returns the new volume identifier (volid) as a plain
			// string; fillAllocatedID stores it in `volume`.
			{Name: "volume", Required: BoolPtr(false), Optional: BoolPtr(true), Computed: BoolPtr(true), ForceNew: true},
		},
	},

	// Storage content one-shot operations.
	{
		Type: "pve_file_upload", Kind: "action", Phase: 5,
		Summary: "Upload a file to a storage (checksum-verified).",
		Invoke:  &Endpoint{Path: "/nodes/{node}/storage/{storage}/upload"},
	},
	{
		Type: "pve_file_download_url", Kind: "action", Phase: 5,
		Summary: "Download a URL into a storage file.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/storage/{storage}/download-url"},
	},
	{
		Type: "pve_file_oci_pull", Kind: "action", Phase: 5,
		Summary: "Pull an OCI image artifact into a storage template volume.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/storage/{storage}/oci-registry-pull"},
	},
	{
		Type: "pve_storage_prune_backups", Kind: "action", Phase: 5,
		Summary: "Prune backups on a storage according to retention options.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/storage/{storage}/prunebackups", Method: "DELETE"},
	},
	{
		Type: "pve_storage_prune_backups_preview", Kind: "data_source", Phase: 5,
		Summary: "Backups that pruning would remove from a storage (dry run).",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/storage/{storage}/prunebackups", ResultName: "backups"}},
	},

	// Storage introspection data sources.
	{
		Type: "pve_storage_identity", Kind: "data_source", Phase: 5,
		Summary: "Identity of a storage backend instance (unique id, sysfs/cluster identity info).",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/storage/{storage}/identity", ResultName: "identity"}},
	},
	{
		Type: "pve_storage_import_metadata", Kind: "data_source", Phase: 5,
		Summary: "Import metadata for a volume (how to import it as a guest).",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/storage/{storage}/import-metadata", ResultName: "metadata"}},
	},
	{
		Type: "pve_filerestore_list", Kind: "data_source", Phase: 5,
		Summary: "File-restore listing of a backup volume (optionally under one path).",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/storage/{storage}/file-restore/list", ResultName: "entries"}},
	},
	{
		Type: "pve_filerestore_download", Kind: "action", Phase: 5,
		Summary: "Download one file from a backup volume via file-restore.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/storage/{storage}/file-restore/download", Method: "GET"},
	},

	// Multipath and SAN (iSCSI / NVMe over Fabrics).
	{
		Type: "pve_multipath_overrides", Kind: "resource", Phase: 5,
		Summary:  "Verbatim cluster-wide multipath.conf sections (devices, overrides, defaults, …).",
		Behavior: "singleton",
		Create:   &Endpoint{Path: "/cluster/multipath/overrides", Method: "PUT"},
		Read:     &Endpoint{Path: "/cluster/multipath/overrides"},
		Update:   &Endpoint{Path: "/cluster/multipath/overrides", Method: "PUT"},
		Attrs:    []AttrRule{{Name: "digest", Skip: true}},
	},
	{
		Type: "pve_multipath_wwid", Kind: "resource", Phase: 5,
		Summary: "Explicit multipath entry for a LUN (alias, node restriction, per-LUN settings).",
		Create:  &Endpoint{Path: "/cluster/multipath/wwid"},
		Read:    &Endpoint{Path: "/cluster/multipath/wwid/{wwid}"},
		Update:  &Endpoint{Path: "/cluster/multipath/wwid/{wwid}"},
		Delete:  &Endpoint{Path: "/cluster/multipath/wwid/{wwid}"},
		Attrs: []AttrRule{
			{Name: "wwid", ForceNew: true},
			{Name: "digest", Skip: true},
		},
	},
	{
		Type: "pve_multipath", Kind: "data_source", Phase: 5,
		Summary: "Cluster multipath configuration: index and explicit WWID entries.",
		Reads: []*Endpoint{
			{Path: "/cluster/multipath", ResultName: "index"},
			{Path: "/cluster/multipath/wwid", ResultName: "wwids"},
		},
	},
	{
		Type: "pve_san_status", Kind: "data_source", Phase: 5,
		Summary: "Cluster SAN status: node initiator names and per-node multipath health of each LUN.",
		Reads: []*Endpoint{
			{Path: "/cluster/san", ResultName: "index"},
			{Path: "/cluster/san/status", ResultName: "status"},
		},
	},
	{
		Type: "pve_node_san", Kind: "data_source", Phase: 5,
		Summary: "SAN view of a node: LUNs, iSCSI initiator/targets, NVMe-oF host identity and controllers.",
		Reads: []*Endpoint{
			{Path: "/nodes/{node}/san", ResultName: "index"},
			{Path: "/nodes/{node}/san/luns", ResultName: "luns"},
			{Path: "/nodes/{node}/san/iscsi", ResultName: "iscsi_index"},
			{Path: "/nodes/{node}/san/iscsi/status", ResultName: "iscsi_status"},
			{Path: "/nodes/{node}/san/iscsi/target", ResultName: "iscsi_targets"},
			{Path: "/nodes/{node}/san/nvmeof", ResultName: "nvmeof_index"},
			{Path: "/nodes/{node}/san/nvmeof/status", ResultName: "nvmeof_status"},
			{Path: "/nodes/{node}/san/nvmeof/controller", ResultName: "nvmeof_controllers"},
		},
	},
	{
		Type: "pve_nvmeof_controller_disconnect", Kind: "action", Phase: 5,
		Summary: "Disconnect one NVMe over Fabrics controller on a node (refused while an in-use namespace has no other path).",
		Invoke:  &Endpoint{Path: "/nodes/{node}/san/nvmeof/controller/{controller}", Method: "DELETE"},
	},

	// Storage plugins.
	{
		Type: "pve_storage_plugins", Kind: "data_source", Phase: 5,
		Summary: "Available storage plugins and their metadata; optionally one plugin by type.",
		Reads: []*Endpoint{
			{Path: "/plugins", ResultName: "index"},
			{Path: "/plugins/storage", ResultName: "storage_index"},
			{Path: "/plugins/storage/plugin", ResultName: "plugins"},
			{Path: "/plugins/storage/plugin/{type}", ResultName: "plugin", SkipIfMissingParam: true},
		},
		Attrs: []AttrRule{
			{Name: "type", Required: BoolPtr(false), Optional: BoolPtr(true), Description: "Plugin type to fetch in detail; the detail read is skipped when unset."},
		},
	},
}
