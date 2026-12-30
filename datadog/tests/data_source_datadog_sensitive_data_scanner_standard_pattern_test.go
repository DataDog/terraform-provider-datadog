package test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDatadogStandardPatternDatasourceNameFilter(t *testing.T) {
	t.Parallel()
	if isRecording() || isReplaying() {
		t.Skip("This test doesn't support recording or replaying")
	}

	_, accProviders := testAccProviders(context.Background(), t)
	name := "AWS Access Key ID Scanner"

	datasource_name := "data.datadog_sensitive_data_scanner_standard_pattern.sample_sp"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccDatasourceStandardPatternConfig(name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						datasource_name, "name", name),
				),
			},
		},
	})
}

func TestAccDatadogStandardPatternDatasourceNameFilterExactMatch(t *testing.T) {
	t.Parallel()
	if isRecording() || isReplaying() {
		t.Skip("This test doesn't support recording or replaying")
	}

	_, accProviders := testAccProviders(context.Background(), t)
	// "Cyprus Tax Identification Number Scanner" also contains this name, ignoring case
	name := "US Tax Identification Number Scanner"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccDatasourceStandardPatternConfig(name),
				Check: resource.TestCheckResourceAttr(
					"data.datadog_sensitive_data_scanner_standard_pattern.sample_sp", "name", name),
			},
		},
	})
}

func TestAccDatadogStandardPatternDatasourceErrorMultiple(t *testing.T) {
	t.Parallel()
	if isRecording() || isReplaying() {
		t.Skip("This test doesn't support recording or replaying")
	}

	_, accProviders := testAccProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccDatasourceStandardPatternConfig("aws"),
				ExpectError: regexp.MustCompile("Your query returned more than one result, please try a more specific search criteria"),
			},
		},
	})
}

func TestAccDatadogStandardPatternDatasourceErrorNotFound(t *testing.T) {
	t.Parallel()
	if isRecording() || isReplaying() {
		t.Skip("This test doesn't support recording or replaying")
	}

	_, accProviders := testAccProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccDatasourceStandardPatternConfig("foobarbaz"),
				ExpectError: regexp.MustCompile("Couldn't find the standard pattern with name foobarbaz"),
			},
		},
	})
}

func TestAccDatadogStandardPatternDatasourceIDFilter(t *testing.T) {
	t.Parallel()
	if isRecording() || isReplaying() {
		t.Skip("This test doesn't support recording or replaying")
	}

	_, accProviders := testAccProviders(context.Background(), t)

	datasourceName := "data.datadog_sensitive_data_scanner_standard_pattern.sample_sp"

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccDatasourceStandardPatternConfigByID("OfGqX8R9TRqAcorxenl2fQ"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(datasourceName, "name", "AWS Access Key ID Scanner"),
					resource.TestCheckResourceAttr(datasourceName, "id", "OfGqX8R9TRqAcorxenl2fQ"),
				),
			},
		},
	})
}

func TestAccDatadogStandardPatternDatasourceIDFilterErrorNotFound(t *testing.T) {
	t.Parallel()
	if isRecording() || isReplaying() {
		t.Skip("This test doesn't support recording or replaying")
	}

	_, accProviders := testAccProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccDatasourceStandardPatternConfigByID("nonexistent-standard-pattern-id"),
				ExpectError: regexp.MustCompile("Couldn't find the standard pattern with id nonexistent-standard-pattern-id"),
			},
		},
	})
}

func testAccDatasourceStandardPatternConfig(name string) string {
	return fmt.Sprintf(`
data "datadog_sensitive_data_scanner_standard_pattern" "sample_sp" {
  filter = "%s"
}`, name)
}

func testAccDatasourceStandardPatternConfigByID(id string) string {
	return fmt.Sprintf(`
data "datadog_sensitive_data_scanner_standard_pattern" "sample_sp" {
  standard_pattern_id = "%s"
}`, id)
}
