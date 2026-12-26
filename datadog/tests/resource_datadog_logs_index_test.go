package test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccDatadogLogsIndex_Basic(t *testing.T) {

	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	uniq := strings.ToLower(strings.ReplaceAll(uniqueEntityName(ctx, t), "_", "-"))

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogCreateLogsIndexConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "name", uniq),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "daily_limit", "200000"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "daily_limit_reset.0.reset_time", "10:00"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "daily_limit_reset.0.reset_utc_offset", "+02:00"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "daily_limit_warning_threshold_percentage", "70"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "disable_daily_limit", "false"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "retention_days", "15"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "flex_retention_days", "180"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "filter.#", "1"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "filter.0.query", "non-existent-query"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "exclusion_filter.#", "0"),
				),
			},
			{
				Config: testAccCheckDatadogUpdateLogsIndexConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "name", uniq),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "daily_limit", "20000"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "daily_limit_reset.0.reset_time", "12:00"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "daily_limit_reset.0.reset_utc_offset", "-02:00"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "daily_limit_warning_threshold_percentage", "99.99"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "disable_daily_limit", "false"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "retention_days", "15"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "filter.0.query", "test:query"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "exclusion_filter.0.name", "Filter coredns logs"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "exclusion_filter.0.is_enabled", "true"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "exclusion_filter.0.filter.0.query", "app:coredns"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "exclusion_filter.0.filter.0.sample_attribute", "@request_id"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "exclusion_filter.0.filter.0.sample_rate", "0.97"),
				),
			},
			{
				Config: testAccCheckDatadogUpdateLogsIndexDisableDailyLimitConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "name", uniq),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "disable_daily_limit", "true"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "retention_days", "15"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "exclusion_filter.#", "0"),
				),
			},
			{
				Config: testAccCheckDatadogUpdateLogsIndexZeroRetentionConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "name", uniq),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "retention_days", "0"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "flex_retention_days", "360"),
				),
			},
			{
				Config: testAccCheckDatadogUpdateLogsIndexDisableFlexRetentionConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "name", uniq),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "retention_days", "15"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_index", "flex_retention_days", "0"),
				),
			},
			{
				Config: testAccCheckDatadogCreateFlexOnlyLogsIndexConfig(uniq + "-flex"),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_flex_index", "name", uniq+"-flex"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_flex_index", "retention_days", "0"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_flex_index", "flex_retention_days", "360"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_flex_index", "filter.#", "1"),
					resource.TestCheckResourceAttr("datadog_logs_index.sample_flex_index", "filter.0.query", "non-existent-flex-query"),
				),
			},
		},
	})
}

func sleep() resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if isReplaying() {
			return nil
		}
		time.Sleep(10 * time.Second)
		return nil
	}
}

func testAccCheckDatadogCreateLogsIndexConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "sample_index" {
  name           = "%s"
  daily_limit    = 200000
  daily_limit_reset {
	reset_time = "10:00"
	reset_utc_offset = "+02:00"
  }
  daily_limit_warning_threshold_percentage = 70
  retention_days = 15
  flex_retention_days = 180
  filter {
    query = "non-existent-query"
  }
}
`, name)
}

func testAccCheckDatadogCreateFlexOnlyLogsIndexConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "sample_flex_index" {
  name           = "%s"
  flex_retention_days = 360
  filter {
    query = "non-existent-flex-query"
  }
}
`, name)
}

func testAccCheckDatadogUpdateLogsIndexConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "sample_index" {
  name                   = "%s"
  daily_limit            = 20000
  daily_limit_reset {
	reset_time = "12:00"
	reset_utc_offset = "-02:00"
  }
  daily_limit_warning_threshold_percentage = 99.99
  disable_daily_limit    = false
  retention_days         = 15
  flex_retention_days = 180
  filter {
    query                = "test:query"
  }
  exclusion_filter {
    name                 = "Filter coredns logs"
    is_enabled           = true
    filter {
      query              = "app:coredns"
      sample_attribute   = "@request_id"
      sample_rate        = 0.97
    }
  }
}
`, name)
}

func testAccCheckDatadogUpdateLogsIndexDisableDailyLimitConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "sample_index" {
  name                   = "%s"
  daily_limit            = 20000
  daily_limit_reset {
	reset_time = "10:00"
	reset_utc_offset = "+02:00"
  }
  daily_limit_warning_threshold_percentage = 70
  disable_daily_limit    = true
  retention_days         = 15
  flex_retention_days = 180
  filter {
    query                = "test:query"
  }
}
`, name)
}

func testAccCheckDatadogUpdateLogsIndexZeroRetentionConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "sample_index" {
  name                   = "%s"
  daily_limit            = 20000
  daily_limit_reset {
	reset_time = "10:00"
	reset_utc_offset = "+02:00"
  }
  daily_limit_warning_threshold_percentage = 70
  disable_daily_limit    = true
  retention_days         = 0
  flex_retention_days = 360
  filter {
    query                = "test:query"
  }
}
`, name)
}

func TestUnitDatadogLogsIndex_InvalidName(t *testing.T) {
	t.Parallel()
	_, accProviders := testAccProviders(context.Background(), t)

	resource.Test(t, resource.TestCase{
		IsUnitTest:        true,
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config:      testAccCheckDatadogLogsIndexInvalidNameConfig("invalid-index_name"),
				ExpectError: regexp.MustCompile("must start with a lowercase letter and contain only lowercase letters, digits, or hyphens"),
			},
		},
	})
}

func testAccCheckDatadogUpdateLogsIndexDisableFlexRetentionConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "sample_index" {
  name                   = "%s"
  daily_limit            = 20000
  daily_limit_reset {
	reset_time = "10:00"
	reset_utc_offset = "+02:00"
  }
  daily_limit_warning_threshold_percentage = 70
  disable_daily_limit    = true
  retention_days         = 15
  flex_retention_days    = 0
  filter {
    query                = "test:query"
  }
}
`, name)
}

func TestAccDatadogLogsIndex_WithTags(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	uniq := strings.ToLower(strings.ReplaceAll(uniqueEntityName(ctx, t), "_", "-"))

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogLogsIndexWithTagsConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "name", uniq),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "team:backend"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "env:test"),
				),
			},
			{
				Config: testAccCheckDatadogLogsIndexWithTagsUpdatedConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "name", uniq),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "tags.#", "3"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "team:frontend"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "env:staging"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "service:api"),
				),
			},
			{
				Config: testAccCheckDatadogLogsIndexWithoutTagsConfig(uniq),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "name", uniq),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "tags.#", "0"),
				),
			},
		},
	})
}

func testAccCheckDatadogLogsIndexInvalidNameConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "invalid_index" {
  name = "%s"
  filter {
    query = "service:test"
  }
}
`, name)
}

func testAccCheckDatadogLogsIndexWithTagsConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "tagged_index" {
  name           = "%s"
  retention_days = 15
  filter {
    query = "non-existent-tags-query"
  }
  tags = ["team:backend", "env:test"]
}
`, name)
}

func testAccCheckDatadogLogsIndexWithTagsUpdatedConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "tagged_index" {
  name           = "%s"
  retention_days = 15
  filter {
    query = "non-existent-tags-query"
  }
  tags = ["team:frontend", "env:staging", "service:api"]
}
`, name)
}

func testAccCheckDatadogLogsIndexWithoutTagsConfig(name string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "tagged_index" {
  name           = "%s"
  retention_days = 15
  filter {
    query = "non-existent-tags-query"
  }
  tags = []
}
`, name)
}

func TestAccDatadogLogsIndex_DefaultTags(t *testing.T) {
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	uniq := strings.ToLower(strings.ReplaceAll(uniqueEntityName(ctx, t), "_", "-"))
	accProvider := testAccProvider(t, accProviders)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{ // Step 1: Default tags merge with resource tags (new key added)
				Config: testAccCheckDatadogLogsIndexWithTagsConfig(uniq),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"default_key": "default_value",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "tags.#", "3"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "team:backend"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "env:test"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "default_key:default_value"),
				),
			},
			{ // Step 2: Resource tags take precedence on key conflict
				Config: testAccCheckDatadogLogsIndexWithTagsConfig(uniq),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"team": "overridden",
						"env":  "overridden",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "team:backend"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "env:test"),
				),
			},
			{ // Step 3: Explicit tags = [] with defaults → only defaults appear
				Config: testAccCheckDatadogLogsIndexWithoutTagsConfig(uniq),
				ProviderFactories: map[string]func() (*schema.Provider, error){
					"datadog": withDefaultTags(accProvider, map[string]interface{}{
						"default_key": "default_value",
					}),
				},
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.tagged_index", "tags.#", "1"),
					resource.TestCheckTypeSetElemAttr("datadog_logs_index.tagged_index", "tags.*", "default_key:default_value"),
				),
			},
		},
	})
}

func TestAccDatadogLogsIndex_RemoveDailyLimit(t *testing.T) {
	skipIfNoCassette(t)
	t.Parallel()
	ctx, accProviders := testAccProviders(context.Background(), t)
	uniq := strings.ToLower(strings.ReplaceAll(uniqueEntityName(ctx, t), "_", "-"))

	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogLogsIndexDailyLimitConfig(uniq, `
  daily_limit = 200000
  daily_limit_reset {
    reset_time       = "10:00"
    reset_utc_offset = "+02:00"
  }
  daily_limit_warning_threshold_percentage = 70`),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.foo", "disable_daily_limit", "false"),
					resource.TestCheckResourceAttr("datadog_logs_index.foo", "daily_limit", "200000"),
				),
			},
			{
				Config: testAccCheckDatadogLogsIndexDailyLimitConfig(uniq, ""),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.foo", "disable_daily_limit", "true"),
					resource.TestCheckResourceAttr("datadog_logs_index.foo", "daily_limit", "0"),
					resource.TestCheckResourceAttr("datadog_logs_index.foo", "daily_limit_reset.#", "0"),
					resource.TestCheckResourceAttr("datadog_logs_index.foo", "daily_limit_warning_threshold_percentage", "0"),
				),
			},
			{
				Config: testAccCheckDatadogLogsIndexDailyLimitConfig(uniq, "daily_limit = 300000"),
				Check: resource.ComposeTestCheckFunc(
					sleep(),
					resource.TestCheckResourceAttr("datadog_logs_index.foo", "disable_daily_limit", "false"),
					resource.TestCheckResourceAttr("datadog_logs_index.foo", "daily_limit", "300000"),
				),
			},
		},
	})
}

func testAccCheckDatadogLogsIndexDailyLimitConfig(name, dailyLimit string) string {
	return fmt.Sprintf(`
resource "datadog_logs_index" "foo" {
  name = "%s"
  %s
  filter {
    query = "non-existent-query"
  }
}
`, name, dailyLimit)
}
