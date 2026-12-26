package test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
)

// This test must not send a report: the schedule is inactive. The API creates it as active before the provider pauses it,
// so its first recurrence is also in 2099 and its recipient is on example.com, a reserved domain.
func TestAccDatadogReportSchedule_Basic(t *testing.T) {
	skipIfNoCassette(t)
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	const name = "datadog_report_schedule.test"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogReportScheduleDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccDatadogReportScheduleConfig(uniq, uniq, `
  description     = "Created by the Terraform provider tests"
  delivery_format = "png"
  template_variables = [
    {
      name   = "env"
      values = ["prod", "staging"]
    },
  ]`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(name, "id"),
					resource.TestCheckResourceAttrPair(name, "resource_id", "datadog_dashboard.test", "id"),
					resource.TestCheckResourceAttr(name, "title", uniq),
					resource.TestCheckResourceAttr(name, "description", "Created by the Terraform provider tests"),
					resource.TestCheckResourceAttr(name, "recipients.#", "1"),
					resource.TestCheckResourceAttr(name, "delivery_format", "png"),
					resource.TestCheckResourceAttr(name, "template_variables.#", "1"),
					resource.TestCheckTypeSetElemNestedAttrs(name, "template_variables.*", map[string]string{"name": "env", "values.#": "2"}),
					resource.TestCheckResourceAttr(name, "status", "inactive"),
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: testAccDatadogReportScheduleConfig(uniq, uniq+"-updated", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "title", uniq+"-updated"),
					resource.TestCheckResourceAttr(name, "description", ""),
					resource.TestCheckResourceAttr(name, "delivery_format", "png"),
					resource.TestCheckResourceAttr(name, "template_variables.#", "0"),
					resource.TestCheckResourceAttr(name, "status", "inactive"),
				),
			},
		},
	})
}

func testAccDatadogReportScheduleConfig(uniq, title, optional string) string {
	return fmt.Sprintf(`
resource "datadog_dashboard" "test" {
  title       = %q
  layout_type = "ordered"
  template_variable {
    name     = "env"
    prefix   = "env"
    defaults = ["prod"]
  }
  widget {
    note_definition {
      content = "Report schedule test"
    }
  }
}

resource "datadog_report_schedule" "test" {
  resource_id   = datadog_dashboard.test.id
  resource_type = "dashboard"
  title         = %q
  recipients    = ["terraform-provider-tests@example.com"]
  rrule         = "DTSTART;TZID=America/New_York:20990105T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO;BYHOUR=9;BYMINUTE=0"
  timezone      = "America/New_York"
  timeframe     = "1w"
  status        = "inactive"
%s
}
`, uniq, title, optional)
}

func testAccCheckDatadogReportScheduleDestroy(provider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_report_schedule" {
				continue
			}
			id, err := uuid.Parse(r.Primary.ID)
			if err != nil {
				return err
			}
			// Terraform versions send different numbers of GETs, which shifts replayed responses, so check with a second DELETE.
			_, httpResponse, err := provider.DatadogApiInstances.GetReportSchedulesApiV2().DeleteReportSchedule(provider.Auth, id)
			if err == nil {
				return fmt.Errorf("report schedule %s still exists", r.Primary.ID)
			}
			if httpResponse == nil || httpResponse.StatusCode != http.StatusNotFound {
				return err
			}
		}
		return nil
	}
}
