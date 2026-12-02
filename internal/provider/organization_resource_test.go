// Copyright Kinde Australia Pty Ltd 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccOrganizationResource(t *testing.T) {
	testName := acctest.RandomWithPrefix("tfacc")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccOrganizationResourceConfig(testName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kinde_organization.test", "name", testName),
					resource.TestCheckResourceAttrSet("kinde_organization.test", "code"),
					resource.TestCheckResourceAttrSet("kinde_organization.test", "id"),
					resource.TestCheckResourceAttrSet("kinde_organization.test", "created_on"),
				),
			},
			// ImportState testing
			{
				ResourceName:      "kinde_organization.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Update and Read testing
			{
				Config: testAccOrganizationResourceConfigUpdate(testName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kinde_organization.test", "name", testName+"-updated"),
					resource.TestCheckResourceAttrSet("kinde_organization.test", "code"),
					resource.TestCheckResourceAttr("kinde_organization.test", "background_color_dark", "#101010"),
				),
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

func testAccOrganizationResourceConfig(name string) string {
	return fmt.Sprintf(`
resource "kinde_organization" "test" {
	name = %[1]q
}
`, name)
}

// testAccOrganizationResourceConfigUpdate leaves out allowed_domains: Kinde
// rejects it with PLAN_LIMIT_REACHED on plans that cannot restrict domains,
// which includes the acceptance test environment. TestOrganizationResourceFake
// covers it.
func testAccOrganizationResourceConfigUpdate(name string) string {
	return fmt.Sprintf(`
resource "kinde_organization" "test" {
	name                  = "%[1]s-updated"
	background_color_dark = "#101010"
}
`, name)
}

// TestOrganizationResourceFake runs the full lifecycle against the in-memory
// fake Kinde API, including the settings Kinde accepts but does not return.
func TestOrganizationResourceFake(t *testing.T) {
	fake := newFakeKinde(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fake.providerConfig() + `
resource "kinde_organization" "test" {
  name        = "Acme"
  sender_name = ""
}
`,
				ExpectError: regexp.MustCompile(`sender_name must not be empty`),
			},
			{
				Config: fake.providerConfig() + `
resource "kinde_organization" "test" {
  name   = "Acme"
  handle = "acme"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kinde_organization.test", "name", "Acme"),
					resource.TestCheckResourceAttr("kinde_organization.test", "handle", "acme"),
					resource.TestCheckResourceAttr("kinde_organization.test", "id", "org_0001"),
					resource.TestCheckResourceAttr("kinde_organization.test", "created_on", "2026-11-30T01:02:03Z"),
					resource.TestCheckResourceAttr("kinde_organization.test", "theme_code", "light"),
					resource.TestCheckResourceAttr("kinde_organization.test", "allowed_domains.#", "0"),
					resource.TestCheckNoResourceAttr("kinde_organization.test", "is_auto_join_domain_list"),
					resource.TestCheckNoResourceAttr("kinde_organization.test", "external_id"),
				),
			},
			{
				ResourceName:      "kinde_organization.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: fake.providerConfig() + `
resource "kinde_organization" "test" {
  name                       = "Acme Updated"
  handle                     = "acme"
  external_id                = "ext-1"
  background_color           = "#ffffff"
  button_color_dark          = "#000000"
  theme_code                 = "user_preference"
  is_auto_membership_enabled = true
  allowed_domains            = ["acme.com", "acme.io"]
  is_auto_join_domain_list   = true
  is_enable_advanced_orgs    = true
  is_enforce_mfa             = false
  sender_name                = "Acme Support"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kinde_organization.test", "name", "Acme Updated"),
					resource.TestCheckResourceAttr("kinde_organization.test", "external_id", "ext-1"),
					resource.TestCheckResourceAttr("kinde_organization.test", "background_color", "#ffffff"),
					resource.TestCheckResourceAttr("kinde_organization.test", "button_color_dark", "#000000"),
					resource.TestCheckResourceAttr("kinde_organization.test", "theme_code", "user_preference"),
					resource.TestCheckResourceAttr("kinde_organization.test", "is_auto_membership_enabled", "true"),
					resource.TestCheckTypeSetElemAttr("kinde_organization.test", "allowed_domains.*", "acme.io"),
					resource.TestCheckResourceAttr("kinde_organization.test", "is_auto_join_domain_list", "true"),
					resource.TestCheckResourceAttr("kinde_organization.test", "is_enforce_mfa", "false"),
					resource.TestCheckResourceAttr("kinde_organization.test", "sender_name", "Acme Support"),
					func(*terraform.State) error {
						for field, want := range map[string]bool{
							"is_auto_join_domain_list": true,
							"is_enable_advanced_orgs":  true,
							"is_enforce_mfa":           false,
						} {
							if got, ok := fake.writeOnlyValue("org_0001", field); !ok || got != want {
								return fmt.Errorf("Kinde received %s = %v (sent: %t), want %t", field, got, ok, want)
							}
						}
						return nil
					},
				),
			},
			{
				ResourceName:      "kinde_organization.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"is_auto_join_domain_list",
					"is_enable_advanced_orgs",
					"is_enforce_mfa",
				},
			},
		},
	})
}
