// Copyright dwhoban 2026
// SPDX-License-Identifier: MPL-2.0

package mapping

// Phase6 — node system management: network staging/apply, node singletons,
// disks, subscription, services, APT, and node power actions.
var Phase6 = []Type{
	{
		Type: "pve_node_network", Kind: "resource", Phase: 6,
		Summary: "Node network interface. Create, update, and delete record a pending change on the node; PVE activates pending changes only when they are applied. Commit them once per node with the pve_node_network_apply action, or set apply_on_change to apply after this interface's create or update. Destroy never applies; pve_node_network_rollback discards pending changes.",
		IDAttrs: []string{"node", "iface"},
		// Mutations record pending changes; Apply commits them only when apply_on_change is true.
		Create: &Endpoint{
			Path: "/nodes/{node}/network",
			Apply: &Endpoint{
				Path:   "/nodes/{node}/network",
				Method: "PUT",
			},
			ApplyIf: "apply_on_change",
		},
		Read: &Endpoint{Path: "/nodes/{node}/network/{iface}"},
		Update: &Endpoint{
			Path: "/nodes/{node}/network/{iface}",
			Apply: &Endpoint{
				Path:   "/nodes/{node}/network",
				Method: "PUT",
			},
			ApplyIf: "apply_on_change",
		},
		Delete: &Endpoint{Path: "/nodes/{node}/network/{iface}"},
		Attrs: []AttrRule{
			{Name: "apply_on_change", Type: "bool", Optional: BoolPtr(true), Add: true, Description: "Apply the node's pending network changes (PUT /nodes/{node}/network) after this interface is created or updated. This commits every pending change on the node, not only this interface's. Unset or false: the change stays pending until the pve_node_network_apply action runs. Destroy never applies. Provider-side setting; never sent to PVE."},
			{Name: "iface", ForceNew: true},
			// The address is set only through cidr/cidr6. PVE reports netmask as a
			// prefix length ("24") but rejects that form on write, so a separate
			// address/netmask pair read back from PVE could never be sent again
			// (every update of an addressed interface failed with 400). PVE
			// derives address/netmask from cidr, so the pair is dropped.
			{Name: "address", Skip: true},
			{Name: "netmask", Skip: true},
			{Name: "address6", Skip: true},
			{Name: "netmask6", Skip: true},
			// PVE rewrites method/method6 on every create and update from whether an
			// address is sent (cidr maps to address): plan them from config.
			{
				Name:        "method",
				Description: "The network configuration method for IPv4. PVE sets `static` when `cidr` is sent, `manual` otherwise.",
				PlanFrom:    &PlanFrom{Attrs: []string{"cidr"}, IfSet: "static", IfUnset: "manual"},
			},
			{
				Name: "method6", Type: "string", Computed: BoolPtr(true), Add: true,
				Description: "The network configuration method for IPv6. PVE sets `static` when `cidr6` is sent, `manual` otherwise.",
				PlanFrom:    &PlanFrom{Attrs: []string{"cidr6"}, IfSet: "static", IfUnset: "manual"},
			},
		},
	},
	{
		Type: "pve_node_network_apply", Kind: "action", Phase: 6,
		Summary: "Apply all pending network changes on a node and reload its network configuration (PUT /nodes/{node}/network).",
		Invoke:  &Endpoint{Path: "/nodes/{node}/network", Method: "PUT"},
	},
	{
		Type: "pve_node_network_rollback", Kind: "action", Phase: 6,
		Summary: "Discard all pending network changes on a node (DELETE /nodes/{node}/network).",
		Invoke:  &Endpoint{Path: "/nodes/{node}/network", Method: "DELETE"},
	},
	{
		Type: "pve_node_dns", Kind: "resource", Phase: 6,
		Summary:  "Node DNS resolver configuration (singleton).",
		Behavior: "singleton",
		Create:   &Endpoint{Path: "/nodes/{node}/dns", Method: "PUT"},
		Read:     &Endpoint{Path: "/nodes/{node}/dns"},
		Update:   &Endpoint{Path: "/nodes/{node}/dns", Method: "PUT"},
	},
	{
		Type: "pve_node_time", Kind: "resource", Phase: 6,
		Summary:  "Node time zone and NTP servers (singleton).",
		Behavior: "singleton",
		Create:   &Endpoint{Path: "/nodes/{node}/time", Method: "PUT"},
		Read:     &Endpoint{Path: "/nodes/{node}/time"},
		Update:   &Endpoint{Path: "/nodes/{node}/time", Method: "PUT"},
	},
	{
		Type: "pve_node_hosts", Kind: "resource", Phase: 6,
		Summary:  "Content of /etc/hosts on a node (singleton; written via POST per API).",
		Behavior: "singleton",
		Create:   &Endpoint{Path: "/nodes/{node}/hosts"}, // POST per apidoc
		Read:     &Endpoint{Path: "/nodes/{node}/hosts"},
	},
	{
		Type: "pve_node_config", Kind: "resource", Phase: 6,
		Summary:  "Node-specific configuration (ACME, description, wake-on-LAN, …) (singleton).",
		Behavior: "singleton",
		Create:   &Endpoint{Path: "/nodes/{node}/config", Method: "PUT"},
		Read:     &Endpoint{Path: "/nodes/{node}/config"},
		Update:   &Endpoint{Path: "/nodes/{node}/config", Method: "PUT"},
		Blocks: []Block{{
			Name:        "acme_domain",
			Description: "ACME domain and validation plugin; list position is the slot number (acme_domain[0] is acmedomain0, up to acmedomain5).",
			Families:    []string{"acmedomain"},
			DefaultKey:  "domain",
			Fields: []BlockField{
				{Name: "domain", Key: "domain", Required: true, Description: "Domain for this node's ACME certificate."},
				{Name: "plugin", Key: "plugin", Description: "ACME plugin ID (DNS validation); omit for standalone."},
				{Name: "alias", Key: "alias", Description: "Alias domain for DNS validation (CNAME delegation)."},
			},
		}},
	},
	{
		Type: "pve_node_disk_lvm", Kind: "resource", Phase: 6,
		Summary: "LVM volume group created on a node's disk(s). The API offers no per-VG read; the list endpoint is filtered by VG name.",
		IDAttrs: []string{"node", "name"},
		Create:  &Endpoint{Path: "/nodes/{node}/disks/lvm"},
		Read: &Endpoint{
			Path:   "/nodes/{node}/disks/lvm",
			Filter: [][2]string{{"name", "name"}},
		},
		Delete: &Endpoint{Path: "/nodes/{node}/disks/lvm/{name}"},
		// No update endpoint: every change recreates.
		AllForceNew: true,
	},
	{
		Type: "pve_node_disk_lvmthin", Kind: "resource", Phase: 6,
		Summary: "LVM-thin pool created on a node's disk(s). Read filters the list endpoint on the thin-LV name (create `name` == list `lv`).",
		IDAttrs: []string{"node", "name"},
		Create:  &Endpoint{Path: "/nodes/{node}/disks/lvmthin"},
		Read: &Endpoint{
			Path:   "/nodes/{node}/disks/lvmthin",
			Filter: [][2]string{{"lv", "name"}},
		},
		Delete:      &Endpoint{Path: "/nodes/{node}/disks/lvmthin/{name}"},
		AllForceNew: true,
	},
	{
		Type: "pve_node_disk_zfs", Kind: "resource", Phase: 6,
		Summary: "ZFS pool created on a node's disk(s).",
		IDAttrs: []string{"node", "name"},
		Create:  &Endpoint{Path: "/nodes/{node}/disks/zfs"},
		Attrs: []AttrRule{
			{Name: "devices", Description: "Block devices for the pool, comma-separated (e.g. `join(\",\", [\"/dev/disk/by-id/nvme-A\", \"/dev/disk/by-id/nvme-B\"])`). `/dev/sdX` paths work too; PVE records each disk by its `/dev/disk/by-id` link. The count must fit `raidlevel`."},
			{Name: "raidlevel", Description: "Pool layout; it decides how many `devices` are needed: `single` exactly 1, `mirror` ≥2, `raid10` an even number ≥4 (mirrored pairs in listed order), `raidz` ≥3, `raidz2` ≥4, `raidz3` ≥5, `draid`/`draid2`/`draid3` ≥3/4/5 (more with `draid_config` data and spares). PVE has no plain stripe (RAID0) layout."},
		},
		Read:        &Endpoint{Path: "/nodes/{node}/disks/zfs/{name}"},
		Delete:      &Endpoint{Path: "/nodes/{node}/disks/zfs/{name}"},
		AllForceNew: true,
	},
	{
		Type: "pve_node_disk_directory", Kind: "resource", Phase: 6,
		Summary: "Directory-formatted disk mounted via systemd unit on a node. Read filters the list endpoint on the underlying device.",
		IDAttrs: []string{"node", "name"},
		Create:  &Endpoint{Path: "/nodes/{node}/disks/directory"},
		Read: &Endpoint{
			Path:   "/nodes/{node}/disks/directory",
			Filter: [][2]string{{"device", "device"}},
		},
		Delete:      &Endpoint{Path: "/nodes/{node}/disks/directory/{name}"},
		AllForceNew: true,
	},
	{
		Type: "pve_node_disk_initgpt", Kind: "action", Phase: 6,
		Summary: "Initialize a disk with a fresh GPT (destructive).",
		Invoke:  &Endpoint{Path: "/nodes/{node}/disks/initgpt"},
	},
	{
		Type: "pve_node_disk_wipe", Kind: "action", Phase: 6,
		Summary: "Wipe a disk (destructive).",
		Invoke:  &Endpoint{Path: "/nodes/{node}/disks/wipedisk", Method: "PUT"},
	},
	{
		Type: "pve_subscription", Kind: "resource", Phase: 6,
		Summary:  "Node subscription key: set via PUT, checked via the API, removable.",
		Behavior: "singleton",
		Create:   &Endpoint{Path: "/nodes/{node}/subscription", Method: "PUT"},
		Read:     &Endpoint{Path: "/nodes/{node}/subscription"},
		Update:   &Endpoint{Path: "/nodes/{node}/subscription", Method: "PUT"},
		Delete:   &Endpoint{Path: "/nodes/{node}/subscription"},
	},
	{
		Type: "pve_node_services", Kind: "data_source", Phase: 6,
		Summary: "Services of a node: list, and per-service detail/state when a service is specified.",
		Reads: []*Endpoint{
			{Path: "/nodes/{node}/services", ResultName: "services"},
			{Path: "/nodes/{node}/services/{service}", ResultName: "detail", SkipIfMissingParam: true},
			{Path: "/nodes/{node}/services/{service}/state", ResultName: "state", SkipIfMissingParam: true},
		},
		Attrs: []AttrRule{
			{Name: "service", Required: BoolPtr(false), Optional: BoolPtr(true)},
		},
	},
	{
		Type: "pve_service_start", Kind: "action", Phase: 6,
		Summary: "Start a service on a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/services/{service}/start"},
	},
	{
		Type: "pve_service_stop", Kind: "action", Phase: 6,
		Summary: "Stop a service on a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/services/{service}/stop"},
	},
	{
		Type: "pve_service_restart", Kind: "action", Phase: 6,
		Summary: "Restart a service on a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/services/{service}/restart"},
	},
	{
		Type: "pve_service_reload", Kind: "action", Phase: 6,
		Summary: "Reload a service on a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/services/{service}/reload"},
	},
	{
		Type: "pve_apt_repositories", Kind: "data_source", Phase: 6,
		Summary: "APT repository configuration of a node: parsed repository files, parse errors, infos, and the standard repositories with their enabled status. Toggle standard repositories with the pve_apt_standard_repository resource.",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt/repositories"}},
	},
	{
		Type: "pve_apt", Kind: "data_source", Phase: 6,
		Summary: "APT package index of a node (package entries).",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt", ResultName: "entries"}},
	},
	{
		Type: "pve_apt_versions", Kind: "data_source", Phase: 6,
		Summary: "Installed/available package versions on a node.",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt/versions", ResultName: "versions"}},
	},
	{
		Type: "pve_apt_changelog", Kind: "data_source", Phase: 6,
		Summary: "Changelog of one package version on a node.",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt/changelog", ResultName: "changelog"}},
	},
	{
		Type: "pve_apt_installed_changelog", Kind: "data_source", Phase: 6,
		Summary: "Debian changelog shipped by an installed package, optionally limited to a version range.",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt/installed-changelog", ResultName: "entries"}},
	},
	{
		Type: "pve_apt_update_changelogs", Kind: "data_source", Phase: 6,
		Summary: "Changelog entries of pending updates on a node, grouped by source package.",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt/update-changelogs", ResultName: "entries"}},
	},
	{
		Type: "pve_apt_history", Kind: "data_source", Phase: 6,
		Summary: "Past APT transactions of a node and their package changes, newest first.",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt/history", ResultName: "transactions"}},
	},
	{
		Type: "pve_apt_transaction_changelogs", Kind: "data_source", Phase: 6,
		Summary: "Changelog entries of the package changes of one past APT transaction.",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt/transaction-changelogs", ResultName: "entries"}},
	},
	{
		Type: "pve_apt_update", Kind: "action", Phase: 6,
		Summary: "Refresh the APT package index on a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/apt/update"},
	},
	{
		Type: "pve_apt_update_status", Kind: "data_source", Phase: 6,
		Summary: "Pending APT package updates of a node (the readable counterpart of the update action).",
		Reads:   []*Endpoint{{Path: "/nodes/{node}/apt/update", ResultName: "updates"}},
	},
	{
		Type: "pve_node_reboot", Kind: "action", Phase: 6,
		Summary: "Reboot a node (POST /status with command=reboot).",
		Invoke:  &Endpoint{Path: "/nodes/{node}/status", CrossPhase: true},
		Attrs:   []AttrRule{{Name: "command", Default: "reboot"}},
	},
	{
		Type: "pve_node_shutdown", Kind: "action", Phase: 6,
		Summary: "Shut a node down (POST /status with command=shutdown).",
		Invoke:  &Endpoint{Path: "/nodes/{node}/status", CrossPhase: true},
		Attrs:   []AttrRule{{Name: "command", Default: "shutdown"}},
	},
	{
		Type: "pve_node_startall", Kind: "action", Phase: 6,
		Summary: "Start all guests on a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/startall"},
	},
	{
		Type: "pve_node_stopall", Kind: "action", Phase: 6,
		Summary: "Stop all guests on a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/stopall"},
	},
	{
		Type: "pve_node_suspendall", Kind: "action", Phase: 6,
		Summary: "Suspend all guests on a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/suspendall"},
	},
	{
		Type: "pve_node_wakeonlan", Kind: "action", Phase: 6,
		Summary: "Send a wake-on-LAN packet to a node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/wakeonlan"},
	},
	{
		Type: "pve_node_migrate_all", Kind: "action", Phase: 6,
		Summary: "Migrate all guests of a node to another node.",
		Invoke:  &Endpoint{Path: "/nodes/{node}/migrateall"},
	},
}
