// Copyright dwhoban 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// PVE 9 responses, by path, on the seed node after `POST /cluster/config`
// created cluster "homelab". /cluster/config is only a directory index, so a
// read must come from /cluster/status.
var clusterResponses = map[string]string{
	"/cluster/config": `[{"name":"apiversion"},{"name":"join"},{"name":"nodes"},{"name":"qdevice"},{"name":"totem"}]`,
	"/cluster/status": `[{"type":"cluster","id":"cluster","name":"homelab","nodes":1,"quorate":1,"version":1},` +
		`{"type":"node","id":"node/pve01","name":"pve01","nodeid":1,"ip":"10.0.10.11","local":1,"online":1,"level":""}]`,
}

func clusterResource(t *testing.T) *TypeDescriptor {
	t.Helper()
	reg, err := GeneratedRegistry()
	if err != nil {
		t.Fatalf("GeneratedRegistry: %v", err)
	}
	for _, d := range reg.Types {
		if d.Name == "pve_cluster" && d.Kind == KindResource {
			return d
		}
	}
	t.Fatal("pve_cluster resource not in registry")
	return nil
}

// Read-after-create of pve_cluster failed with "array response but no
// result attribute", so every create errored and left the resource tainted.
func TestClusterReadAfterCreate(t *testing.T) {
	d := clusterResource(t)
	body, ok := clusterResponses[d.Read.Path]
	if !ok {
		t.Fatalf("no recorded response for read path %s", d.Read.Path)
	}
	values := map[string]attr.Value{"clustername": types.StringValue("homelab")}
	found, err := applyReadResponse(d, d.Read, json.RawMessage(body), values, reconcileAfterApply)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !found {
		t.Fatal("read reported the cluster gone")
	}
	if got, ok := values["clustername"].(types.String); !ok || got.ValueString() != "homelab" {
		t.Fatalf("clustername = %v, want homelab", values["clustername"])
	}
}

// A standalone node (no cluster) lists only itself: the cluster is gone.
func TestClusterReadStandaloneIsGone(t *testing.T) {
	d := clusterResource(t)
	if d.Read.Path != "/cluster/status" {
		t.Skipf("read path %s", d.Read.Path)
	}
	body := `[{"type":"node","id":"node/pve01","name":"pve01","nodeid":0,"ip":"10.0.10.11","local":1,"online":1,"level":""}]`
	values := map[string]attr.Value{"clustername": types.StringValue("homelab")}
	found, err := applyReadResponse(d, d.Read, json.RawMessage(body), values, reconcileRefresh)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if found {
		t.Fatal("read found a cluster on a standalone node")
	}
}
