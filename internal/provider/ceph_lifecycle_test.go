// Copyright dwhoban 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	pathpkg "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// PVE 9.3 responses, by path. The item paths /ceph/osd/{osdid} and
// /ceph/pool/{name} are only directory indexes.
func cephServer(t *testing.T, disks string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api2/json")
		switch {
		case strings.Contains(path, "/tasks/"):
			writeData(w, map[string]any{"status": "stopped", "exitstatus": "OK"})
		case r.Method == http.MethodPost && path == "/nodes/pve01/ceph/osd":
			writeData(w, "UPID:pve01:0001:0002:0003:cephcreateosd:nvme2n1:root@pam:")
		case r.Method == http.MethodPost && path == "/nodes/pve01/ceph/pool":
			writeData(w, "UPID:pve01:0001:0002:0003:cephcreatepool:vms:root@pam:")
		case path == "/nodes/pve01/disks/list":
			writeData(w, json.RawMessage(disks))
		case strings.HasPrefix(path, "/nodes/pve01/ceph/osd/"):
			writeData(w, json.RawMessage(`[{"name":"metadata"},{"name":"lv-info"}]`))
		case path == "/nodes/pve01/ceph/pool/vms":
			writeData(w, json.RawMessage(`[{"name":"status"}]`))
		case path == "/nodes/pve01/ceph/pool/vms/status":
			writeData(w, json.RawMessage(`{"id":2,"name":"vms","size":3,"min_size":2,"pg_num":128,"pgp_num":128,"crush_rule":"replicated-nvme","pg_autoscale_mode":"on","target_size":null,"target_size_ratio":1}`))
		case path == "/nodes/pve01/ceph/pool/gone/status":
			writeErr(w, http.StatusInternalServerError, "error with 'osd pool get': mon_cmd failed - unrecognized pool 'gone'")
		default:
			writeErr(w, http.StatusInternalServerError, "unhandled "+r.Method+" "+path)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func registryResource(t *testing.T, name string) *TypeDescriptor {
	t.Helper()
	reg, err := GeneratedRegistry()
	if err != nil {
		t.Fatalf("GeneratedRegistry: %v", err)
	}
	for _, d := range reg.Types {
		if d.Name == name && d.Kind == KindResource {
			return d
		}
	}
	t.Fatalf("%s resource not in registry", name)
	return nil
}

func createCeph(t *testing.T, name, disks string, values map[string]attr.Value) (*genericResource, *resource.CreateResponse) {
	t.Helper()
	d := registryResource(t, name)
	r := &genericResource{engineBase: engineBase{desc: d, client: clusterTestClient(t, cephServer(t, disks).URL)}}
	schema := buildResourceSchema(d)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: schema}}
	r.Create(ctxbg(), resource.CreateRequest{Plan: tfsdk.Plan{Raw: toTFWith(d, values), Schema: schema}}, resp)
	return r, resp
}

var osdPlan = map[string]attr.Value{
	"id": types.StringUnknown(), "node": types.StringValue("pve01"), "osdid": types.Int64Unknown(),
	"dev": types.StringValue("/dev/disk/by-id/nvme-CT1000T500SSD5_X"), "crush_device_class": types.StringValue("nvme"),
}

// The OSD id comes from the disk list: the create task names only the disk.
// OSD 0 is a valid id, and PVE sends it as a string or a number.
func TestCephOSDCreateResolvesID(t *testing.T) {
	for _, osdid := range []string{`"0"`, `0`} {
		disks := `[{"devpath":"/dev/nvme0n1","osdid":-1,"used":"LVM"},{"devpath":"/dev/nvme2n1","osdid":` + osdid + `,"used":"LVM"}]`
		r, resp := createCeph(t, "pve_ceph_osd", disks, osdPlan)
		if resp.Diagnostics.HasError() {
			t.Fatalf("osdid %s: Create: %v", osdid, resp.Diagnostics)
		}
		var id, class types.String
		resp.State.GetAttribute(ctxbg(), pathpkg.Root("id"), &id)
		resp.State.GetAttribute(ctxbg(), pathpkg.Root("crush_device_class"), &class)
		if id.ValueString() != "pve01/0" || class.ValueString() != "nvme" {
			t.Errorf("osdid %s: id = %q, class = %q", osdid, id.ValueString(), class.ValueString())
		}
		read := &resource.ReadResponse{State: resp.State}
		r.Read(ctxbg(), resource.ReadRequest{State: resp.State}, read)
		if read.Diagnostics.HasError() || read.State.Raw.IsNull() {
			t.Errorf("osdid %s: Read removed the OSD or failed: %v", osdid, read.Diagnostics)
		}
	}
}

// A disk without an OSD after a successful task must not become OSD -1.
func TestCephOSDCreateWithoutID(t *testing.T) {
	_, resp := createCeph(t, "pve_ceph_osd", `[{"devpath":"/dev/nvme2n1","osdid":-1}]`, osdPlan)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "terraform import") {
		t.Fatalf("diagnostics = %v, want an error naming terraform import", resp.Diagnostics)
	}
}

func TestCephPoolCreateAndVanish(t *testing.T) {
	r, resp := createCeph(t, "pve_ceph_pool", `[]`, map[string]attr.Value{
		"id": types.StringUnknown(), "node": types.StringValue("pve01"), "name": types.StringValue("vms"),
		"crush_rule": types.StringValue("replicated-nvme"), "pg_autoscale_mode": types.StringValue("on"),
		"size": types.Int64Value(3), "min_size": types.Int64Value(2), "target_size_ratio": types.Float64Value(1),
	})
	if resp.Diagnostics.HasError() {
		t.Fatalf("Create: %v", resp.Diagnostics)
	}
	// The autoscaler changes pg_num, so an unset pg_num must stay unset.
	var pgNum types.Int64
	resp.State.GetAttribute(ctxbg(), pathpkg.Root("pg_num"), &pgNum)
	if !pgNum.IsNull() {
		t.Errorf("pg_num = %v, want null", pgNum)
	}
	resp.State.SetAttribute(ctxbg(), pathpkg.Root("name"), "gone")
	read := &resource.ReadResponse{State: resp.State}
	r.Read(ctxbg(), resource.ReadRequest{State: resp.State}, read)
	if read.Diagnostics.HasError() || !read.State.Raw.IsNull() {
		t.Errorf("Read of a deleted pool: diagnostics %v, want the resource removed", read.Diagnostics)
	}
}
