package test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

const datadogDashboardExperienceTypeConfig = `
resource "datadog_dashboard" "experience_type_dashboard" {
  title           = "{{uniq}}"
  layout_type     = "ordered"
  experience_type = "{{experience_type}}"

  widget {
    note_definition {
      content = "Widget 1"
    }
  }
}
`

func TestAccDatadogDashboardExperienceType(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProvidersWithCassette(context.Background(), t, t.Name())
	accProvider := testAccProvider(t, accProviders)
	uniq := uniqueEntityName(ctx, t)
	name := "datadog_dashboard.experience_type_dashboard"
	config := func(experienceType string) string {
		return disableDashboardPlanValidation(strings.NewReplacer("{{uniq}}", uniq, "{{experience_type}}", experienceType).Replace(datadogDashboardExperienceTypeConfig))
	}

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		CheckDestroy:      checkDashboardDestroy(accProvider),
		Steps: []resource.TestStep{
			{
				Config: config("product_analytics"),
				Check: resource.ComposeTestCheckFunc(
					checkDashboardExists(accProvider),
					resource.TestCheckResourceAttr(name, "title", uniq),
					resource.TestCheckResourceAttr(name, "experience_type", "product_analytics"),
				),
			},
			{
				// The API leaves experience_type out of responses to Terraform.
				ResourceName:            name,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"experience_type"},
			},
			{
				Config: config("default"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(name, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					checkDashboardExists(accProvider),
					resource.TestCheckResourceAttr(name, "experience_type", "default"),
				),
			},
		},
	})
}
