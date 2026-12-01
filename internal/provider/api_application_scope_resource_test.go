// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAPIApplicationScopeResourcesFake grants an API scope to an M2M
// application end to end against the in-memory fake Kinde API.
func TestAPIApplicationScopeResourcesFake(t *testing.T) {
	fake := newFakeKinde(t)
	fake.seedAPI("api_orders", "app_m2m")

	config := func(description string) string {
		return fake.providerConfig() + `
resource "kinde_api_scope" "read_orders" {
  api_id      = "api_orders"
  key         = "read:orders"
  description = "` + description + `"
}

resource "kinde_api_application_authorization" "m2m" {
  api_id         = "api_orders"
  application_id = "app_m2m"
}

resource "kinde_api_application_scope" "m2m_read_orders" {
  api_id         = kinde_api_application_authorization.m2m.api_id
  application_id = kinde_api_application_authorization.m2m.application_id
  scope_id       = kinde_api_scope.read_orders.id
}

data "kinde_api_scopes" "orders" {
  api_id     = "api_orders"
  depends_on = [kinde_api_scope.read_orders]
}
`
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()

			api := fake.apis["api_orders"]
			if len(api.scopes) != 0 || api.applications["app_m2m"] || len(api.grants["app_m2m"]) != 0 {
				return fmt.Errorf("destroy left state behind: scopes=%v authorized=%t grants=%v", api.scopes, api.applications["app_m2m"], api.grants["app_m2m"])
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: config("Read orders"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kinde_api_scope.read_orders", "id", "scope_0001"),
					resource.TestCheckResourceAttr("kinde_api_scope.read_orders", "description", "Read orders"),
					resource.TestCheckResourceAttr("kinde_api_application_authorization.m2m", "id", "api_orders:app_m2m"),
					resource.TestCheckResourceAttr("kinde_api_application_scope.m2m_read_orders", "id", "api_orders:app_m2m:scope_0001"),
					resource.TestCheckResourceAttr("data.kinde_api_scopes.orders", "scopes.#", "1"),
					resource.TestCheckResourceAttr("data.kinde_api_scopes.orders", "scopes.0.key", "read:orders"),
					resource.TestCheckResourceAttr("data.kinde_api_scopes.orders", "scopes.0.id", "scope_0001"),
				),
			},
			{
				Config: config("Read all orders"),
				Check:  resource.TestCheckResourceAttr("kinde_api_scope.read_orders", "description", "Read all orders"),
			},
			{
				ResourceName:      "kinde_api_scope.read_orders",
				ImportState:       true,
				ImportStateId:     "api_orders:scope_0001",
				ImportStateVerify: true,
			},
			{
				ResourceName:      "kinde_api_application_authorization.m2m",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "kinde_api_application_scope.m2m_read_orders",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Revoking the authorization outside Terraform also removes the
			// grant, and Kinde then answers grant reads with
			// APPLICATION_NOT_AUTHORIZED. The next apply restores both.
			{
				PreConfig: func() {
					fake.mu.Lock()
					defer fake.mu.Unlock()
					api := fake.apis["api_orders"]
					api.applications["app_m2m"] = false
					delete(api.grants, "app_m2m")
				},
				Config: config("Read all orders"),
				Check: func(*terraform.State) error {
					fake.mu.Lock()
					defer fake.mu.Unlock()
					api := fake.apis["api_orders"]
					if _, granted := api.grants["app_m2m"]["scope_0001"]; !api.applications["app_m2m"] || !granted {
						return fmt.Errorf("apply did not restore the revoked authorization and grant: authorized=%t grants=%v", api.applications["app_m2m"], api.grants["app_m2m"])
					}
					return nil
				},
			},
		},
	})
}

func TestAccAPIApplicationScopeResources(t *testing.T) {
	testName := acctest.RandomWithPrefix("tfacc")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "kinde_api" "test" {
  name     = %[1]q
  audience = "https://%[1]s.example.com"
}

resource "kinde_application" "test" {
  name = %[1]q
  type = "m2m"
}

resource "kinde_api_scope" "test" {
  api_id      = kinde_api.test.id
  key         = "read:%[1]s"
  description = "Acceptance test scope"
}

resource "kinde_api_application_authorization" "test" {
  api_id         = kinde_api.test.id
  application_id = kinde_application.test.client_id
}

resource "kinde_api_application_scope" "test" {
  api_id         = kinde_api_application_authorization.test.api_id
  application_id = kinde_api_application_authorization.test.application_id
  scope_id       = kinde_api_scope.test.id
}

data "kinde_api_scopes" "test" {
  api_id     = kinde_api.test.id
  depends_on = [kinde_api_scope.test]
}
`, testName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("kinde_api_scope.test", "id"),
					resource.TestCheckResourceAttrPair("kinde_api_application_scope.test", "scope_id", "kinde_api_scope.test", "id"),
					resource.TestCheckTypeSetElemNestedAttrs("data.kinde_api_scopes.test", "scopes.*", map[string]string{
						"key": "read:" + testName,
					}),
				),
			},
			{
				ResourceName:      "kinde_api_application_scope.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "kinde_api_application_authorization.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
