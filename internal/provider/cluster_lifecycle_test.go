// Copyright dwhoban 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// clusterStub answers the pve_cluster endpoints. POST /cluster/config is a
// UPID task; GET /cluster/status hides the cluster entry for the first
// `omit` status reads after the create (omit < 0 hides it forever) and while
// gone is true. Everything else (version, task status) is fakePVE.
type clusterStub struct {
	*fakePVE
	node string
	omit int

	mu                sync.Mutex
	posts             int
	statusReads       int
	form              url.Values
	statusAfterCreate int
	gone              bool
}

func (s *clusterStub) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (s *clusterStub) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api2/json/cluster/config" && r.Method == http.MethodPost:
		_ = r.ParseForm()
		s.mu.Lock()
		s.form = r.PostForm
		s.posts++
		s.mu.Unlock()
		writeData(w, "UPID:pve01:0000ABCD:00000123:6789DEF0:clustercreate:homelab:root@pam:")

	case r.URL.Path == "/api2/json/cluster/status" && r.Method == http.MethodGet:
		s.mu.Lock()
		s.statusReads++
		if s.posts > 0 {
			s.statusAfterCreate++
		}
		entries := []map[string]any{
			{"type": "node", "id": "node/" + s.node, "name": s.node, "nodeid": 0, "local": 1, "online": 1, "level": ""},
		}
		if s.posts > 0 && !s.gone && s.omit >= 0 && s.statusAfterCreate > s.omit {
			entries = append([]map[string]any{
				{"type": "cluster", "id": "cluster", "name": "homelab", "nodes": 1, "quorate": 1, "version": 1},
			}, entries...)
		}
		s.mu.Unlock()
		writeData(w, entries)

	default:
		s.fakePVE.serve(w, r)
	}
}

// A create whose /cluster/status entry lags behind the task must wait until
// the cluster is listed and then record state; refresh/import still see a
// missing entry as gone.
func TestClusterResourceLifecycle(t *testing.T) {
	stub := &clusterStub{fakePVE: newFakePVE(), node: "pve01", omit: 2}
	apiURL := stub.start(t)
	providerFactories := map[string]func() (tfprotov6.ProviderServer, error){
		"pve": providerserver.NewProtocol6WithError(&pveProvider{version: "test", getenv: func(string) string { return "" }}),
	}
	config := fmt.Sprintf(`
provider "pve" {
  api_url   = %[1]q
  api_token = "root@pam!t=test"
  insecure  = true
}

resource "pve_cluster" "test" {
  clustername = "homelab"

  link {
    address = "10.0.16.10"
  }

  link {
    address = "10.0.10.10"
  }
}
`, apiURL)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("pve_cluster.test", tfjsonpath.New("id"), knownvalue.StringExact("homelab")),
					statecheck.ExpectKnownValue("pve_cluster.test", tfjsonpath.New("clustername"), knownvalue.StringExact("homelab")),
					statecheck.ExpectKnownValue("pve_cluster.test", tfjsonpath.New("link").AtSliceIndex(0).AtMapKey("address"), knownvalue.StringExact("10.0.16.10")),
					statecheck.ExpectKnownValue("pve_cluster.test", tfjsonpath.New("link").AtSliceIndex(1).AtMapKey("address"), knownvalue.StringExact("10.0.10.10")),
				},
			},
			{
				ResourceName:            "pve_cluster.test",
				ImportState:             true,
				ImportStateId:           "homelab",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"link"},
			},
			{
				PreConfig: func() {
					stub.mu.Lock()
					stub.gone = true
					stub.mu.Unlock()
				},
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				RefreshPlanChecks: resource.RefreshPlanChecks{
					PostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("pve_cluster.test", plancheck.ResourceActionCreate),
					},
				},
			},
		},
	})

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if stub.posts != 1 {
		t.Fatalf("POST /cluster/config count = %d, want 1", stub.posts)
	}
}
