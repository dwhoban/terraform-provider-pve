// Copyright dwhoban 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	pathpkg "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/dwhoban/terraform-provider-pve/internal/pveclient"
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

func clusterTestClient(t *testing.T, srvURL string) *pveclient.Client {
	t.Helper()
	c, err := pveclient.NewClient(pveclient.Config{
		URL:           srvURL,
		Credentials:   pveclient.Credentials{APIToken: "root@pam!t=test"},
		Insecure:      true,
		RetryMax:      1,
		RetryBaseWait: 1,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c
}

func clusterCreateValues(t *testing.T, d *TypeDescriptor) map[string]attr.Value {
	t.Helper()
	linkAttr, ok := d.Attr("link")
	if !ok {
		t.Fatal("pve_cluster has no link attribute")
	}
	return map[string]attr.Value{
		"id":          types.StringUnknown(),
		"clustername": types.StringValue("homelab"),
		"link": blockValue(linkAttr, []map[string]attr.Value{
			{"address": types.StringValue("10.0.16.10")},
			{"address": types.StringValue("10.0.10.10")},
		}),
	}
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

// A standalone node (no cluster) lists only itself: the cluster is gone,
// even when the node's hostname equals the cluster name.
func TestClusterReadStandaloneIsGone(t *testing.T) {
	d := clusterResource(t)
	for _, node := range []string{"pve01", "homelab"} {
		t.Run(node, func(t *testing.T) {
			body := fmt.Sprintf(`[{"type":"node","id":"node/%[1]s","name":"%[1]s","nodeid":0,"ip":"10.0.10.11","local":1,"online":1,"level":""}]`, node)
			values := map[string]attr.Value{"clustername": types.StringValue("homelab")}
			found, err := applyReadResponse(d, d.Read, json.RawMessage(body), values, reconcileRefresh)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if found {
				t.Fatal("read found a cluster on a standalone node")
			}
		})
	}
}

// Create polls /cluster/status until the cluster entry is listed, then
// records state. The node is named homelab too, so only the type=cluster
// constant filter selects the real cluster entry.
func TestClusterCreateWaitsForStatusEntry(t *testing.T) {
	stub := &clusterStub{fakePVE: newFakePVE(), node: "homelab", omit: 2}
	c := clusterTestClient(t, stub.start(t))
	d := clusterResource(t)
	r := &genericResource{
		engineBase: engineBase{desc: d, client: c},
		wait:       visibilityWait{interval: time.Millisecond, timeout: 5 * time.Second},
	}
	ctx := ctxbg()
	schema := buildResourceSchema(d)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schema}}
	r.Create(ctx, resource.CreateRequest{
		Plan: tfsdk.Plan{Raw: toTFWith(d, clusterCreateValues(t, d)), Schema: schema},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Create: %v", resp.Diagnostics)
	}

	var gotID, gotName types.String
	if diags := resp.State.GetAttribute(ctx, pathpkg.Root("id"), &gotID); diags.HasError() || gotID.ValueString() != "homelab" {
		t.Fatalf("state id = %q (diags %v)", gotID.ValueString(), diags)
	}
	if diags := resp.State.GetAttribute(ctx, pathpkg.Root("clustername"), &gotName); diags.HasError() || gotName.ValueString() != "homelab" {
		t.Fatalf("state clustername = %q (diags %v)", gotName.ValueString(), diags)
	}
	var links types.List
	if diags := resp.State.GetAttribute(ctx, pathpkg.Root("link"), &links); diags.HasError() {
		t.Fatalf("state link: %v", diags)
	}
	if len(links.Elements()) != 2 {
		t.Fatalf("state link count = %d, want 2", len(links.Elements()))
	}
	for i, want := range []string{"10.0.16.10", "10.0.10.10"} {
		obj, ok := links.Elements()[i].(types.Object)
		if !ok {
			t.Fatalf("link[%d] is %T, want object", i, links.Elements()[i])
		}
		addr, ok := obj.Attributes()["address"].(types.String)
		if !ok || addr.ValueString() != want {
			t.Fatalf("link[%d].address = %v, want %s", i, obj.Attributes()["address"], want)
		}
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if stub.posts != 1 {
		t.Fatalf("POST /cluster/config count = %d, want 1", stub.posts)
	}
	if got := stub.form.Get("link0"); !strings.Contains(got, "10.0.16.10") {
		t.Fatalf("link0 = %q, want it to contain 10.0.16.10", got)
	}
	if got := stub.form.Get("link1"); !strings.Contains(got, "10.0.10.10") {
		t.Fatalf("link1 = %q, want it to contain 10.0.10.10", got)
	}
	if stub.statusReads != 3 {
		t.Fatalf("GET /cluster/status count = %d, want 3", stub.statusReads)
	}
}

// A create whose cluster entry never appears fails after the wait, pointing
// at terraform import, and records no state.
func TestClusterCreateVisibilityTimeout(t *testing.T) {
	stub := &clusterStub{fakePVE: newFakePVE(), node: "pve01", omit: -1}
	c := clusterTestClient(t, stub.start(t))
	d := clusterResource(t)
	r := &genericResource{
		engineBase: engineBase{desc: d, client: c},
		wait:       visibilityWait{interval: time.Millisecond, timeout: 20 * time.Millisecond},
	}
	ctx := ctxbg()
	schema := buildResourceSchema(d)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schema}}
	r.Create(ctx, resource.CreateRequest{
		Plan: tfsdk.Plan{Raw: toTFWith(d, clusterCreateValues(t, d)), Schema: schema},
	}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("Create succeeded without ever listing the cluster")
	}
	if got := resp.Diagnostics[0].Summary(); got != "Error Reading pve_cluster After Create" {
		t.Fatalf("summary = %q, want Error Reading pve_cluster After Create", got)
	}
	detail := resp.Diagnostics[0].Detail()
	if !strings.Contains(detail, "terraform import") || !strings.Contains(detail, `"homelab"`) {
		t.Fatalf("detail = %q, want it to mention terraform import and \"homelab\"", detail)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("Create recorded state despite the visibility timeout")
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if stub.posts != 1 {
		t.Fatalf("POST /cluster/config count = %d, want 1", stub.posts)
	}
}

// Refresh sees a missing cluster entry as gone immediately: no wait loops.
func TestClusterRefreshGoneDoesNotWait(t *testing.T) {
	stub := &clusterStub{fakePVE: newFakePVE(), node: "pve01", omit: -1}
	c := clusterTestClient(t, stub.start(t))
	d := clusterResource(t)
	r := &genericResource{engineBase: engineBase{desc: d, client: c}}
	ctx := ctxbg()
	schema := buildResourceSchema(d)
	raw := toTF(d, map[string]attr.Value{
		"id":          types.StringValue("homelab"),
		"clustername": types.StringValue("homelab"),
	})
	reqState := tfsdk.State{Raw: raw, Schema: schema}
	resp := &resource.ReadResponse{State: reqState}
	r.Read(ctx, resource.ReadRequest{State: reqState}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Read: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("Read kept state for a missing cluster")
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if stub.statusReads != 1 {
		t.Fatalf("GET /cluster/status count = %d, want 1", stub.statusReads)
	}
}
