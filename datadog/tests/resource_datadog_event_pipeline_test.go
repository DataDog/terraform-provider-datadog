package test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// Every test pipeline is disabled and filters on a query that matches no event, so the tests
// are safe to run in a shared organization: the pipelines never process real events.
const eventPipelineTestNoMatchQuery = "source:tf-acc-test-no-match"

// eventPipelineEmptyPlanChecks asserts that a refresh and plan after the apply shows no diff.
// terraform-plugin-testing already runs a post-apply plan and fails on a non-empty plan, but
// the explicit check documents the requirement and keeps it if that default ever changes.
var eventPipelineEmptyPlanChecks = resource.ConfigPlanChecks{
	PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
}

// TestAccDatadogEventPipeline_Basic creates a pipeline with every processor type except
// reference_table_lookup_processor (see TestAccDatadogEventPipeline_ReferenceTableLookup),
// then adds, removes and reorders processors, imports it and destroys it.
func TestAccDatadogEventPipeline_Basic(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_event_pipeline.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogEventPipelineDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config:           testAccCheckDatadogEventPipelineAllTypesConfig(uniq),
				ConfigPlanChecks: eventPipelineEmptyPlanChecks,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogEventPipelineExists(providers.frameworkProvider),
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttr(resourceName, "name", uniq),
					resource.TestCheckResourceAttr(resourceName, "is_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "is_read_only", "false"),
					resource.TestCheckResourceAttr(resourceName, "description", "Terraform acceptance test pipeline"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(resourceName, "tags.*", "team:tf-acc-test"),
					resource.TestCheckResourceAttr(resourceName, "filter.query", eventPipelineTestNoMatchQuery),
					resource.TestCheckResourceAttr(resourceName, "processors.#", "10"),

					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.name", "grok"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.source", "message"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.samples.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.grok.support_rules", "user %{word:user.name}"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.grok.match_rules", "rule %{user} logged in"),

					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.name", "attribute remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.sources.0", "env_tag"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.source_type", "tag"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.target", "env"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.target_type", "attribute"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.target_format", "string"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.preserve_source", "true"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.override_on_conflict", "false"),

					resource.TestCheckResourceAttr(resourceName, "processors.2.category_processor.name", "category"),
					resource.TestCheckResourceAttr(resourceName, "processors.2.category_processor.target", "severity"),
					resource.TestCheckResourceAttr(resourceName, "processors.2.category_processor.categories.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "processors.2.category_processor.categories.0.name", "high"),
					resource.TestCheckResourceAttr(resourceName, "processors.2.category_processor.categories.0.filter.query", "@priority:P1"),

					resource.TestCheckResourceAttr(resourceName, "processors.3.aggregation_key_processor.name", "aggregation key"),
					resource.TestCheckResourceAttr(resourceName, "processors.3.aggregation_key_processor.sources.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "processors.3.aggregation_key_processor.overwrite_existing", "true"),

					resource.TestCheckResourceAttr(resourceName, "processors.4.arithmetic_processor.name", "arithmetic"),
					resource.TestCheckResourceAttr(resourceName, "processors.4.arithmetic_processor.expression", "@duration * 1000"),
					resource.TestCheckResourceAttr(resourceName, "processors.4.arithmetic_processor.target", "duration_ms"),
					resource.TestCheckResourceAttr(resourceName, "processors.4.arithmetic_processor.is_replace_missing", "true"),

					resource.TestCheckResourceAttr(resourceName, "processors.5.date_remapper.name", "date remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.5.date_remapper.sources.0", "event_time"),

					resource.TestCheckResourceAttr(resourceName, "processors.6.lookup_processor.name", "lookup"),
					resource.TestCheckResourceAttr(resourceName, "processors.6.lookup_processor.lookup_table.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "processors.6.lookup_processor.default_lookup", "unknown"),

					resource.TestCheckResourceAttr(resourceName, "processors.7.service_remapper.name", "service remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.7.service_remapper.sources.0", "app"),

					resource.TestCheckResourceAttr(resourceName, "processors.8.status_remapper.name", "status remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.8.status_remapper.sources.0", "level"),

					resource.TestCheckResourceAttr(resourceName, "processors.9.string_builder_processor.name", "string builder"),
					resource.TestCheckResourceAttr(resourceName, "processors.9.string_builder_processor.template", "%{host} is %{status}"),
					resource.TestCheckResourceAttr(resourceName, "processors.9.string_builder_processor.target", "summary"),
				),
			},
			{
				// Removes lookup_processor, adds a second attribute_remapper and moves
				// status_remapper to the front.
				Config: testAccCheckDatadogEventPipelineAllTypesUpdatedConfig(uniq),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: eventPipelineEmptyPlanChecks.PostApplyPostRefresh,
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogEventPipelineExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(resourceName, "name", uniq+"-updated"),
					resource.TestCheckResourceAttr(resourceName, "is_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "processors.#", "10"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.status_remapper.name", "status remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.grok_parser.name", "grok"),
					resource.TestCheckResourceAttr(resourceName, "processors.2.attribute_remapper.name", "attribute remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.3.category_processor.name", "category"),
					resource.TestCheckResourceAttr(resourceName, "processors.4.aggregation_key_processor.name", "aggregation key"),
					resource.TestCheckResourceAttr(resourceName, "processors.5.arithmetic_processor.name", "arithmetic"),
					resource.TestCheckResourceAttr(resourceName, "processors.6.date_remapper.name", "date remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.7.service_remapper.name", "service remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.8.string_builder_processor.name", "string builder"),
					resource.TestCheckResourceAttr(resourceName, "processors.9.attribute_remapper.name", "host remapper"),
					resource.TestCheckResourceAttr(resourceName, "processors.9.attribute_remapper.sources.0", "hostname"),
					resource.TestCheckResourceAttr(resourceName, "processors.9.attribute_remapper.target", "host"),
					resource.TestCheckNoResourceAttr(resourceName, "processors.9.attribute_remapper.target_format"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccDatadogEventPipeline_RFCA2Example applies the RFC's A2 example pipeline (Nagios
// alerts: grok parser, attribute remapper, category processor, aggregation key processor).
// It differs from the RFC only in being disabled and using a filter that matches no events,
// so it is safe in a shared org. It then imports it and empties the processors list.
func TestAccDatadogEventPipeline_RFCA2Example(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_event_pipeline.nagios"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogEventPipelineDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config:           testAccCheckDatadogEventPipelineRFCA2Config(uniq),
				ConfigPlanChecks: eventPipelineEmptyPlanChecks,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogEventPipelineExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(resourceName, "name", uniq),
					resource.TestCheckResourceAttr(resourceName, "is_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "description", "Normalize Nagios alerts and group them by host and service"),
					resource.TestCheckResourceAttr(resourceName, "tags.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "processors.#", "4"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.source", "message"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.samples.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.grok.support_rules", ""),
					resource.TestCheckResourceAttr(resourceName, "processors.0.grok_parser.grok.match_rules", "nagios_check %{word:check.state} - %{data:check.output}"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.attribute_remapper.target", "state"),
					resource.TestCheckResourceAttr(resourceName, "processors.2.category_processor.categories.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "processors.3.aggregation_key_processor.sources.#", "3"),
					resource.TestCheckResourceAttr(resourceName, "processors.3.aggregation_key_processor.overwrite_existing", "false"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config:           testAccCheckDatadogEventPipelineNoProcessorsConfig(uniq),
				ConfigPlanChecks: eventPipelineEmptyPlanChecks,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogEventPipelineExists(providers.frameworkProvider),
					resource.TestCheckNoResourceAttr(resourceName, "processors.#"),
					resource.TestCheckNoResourceAttr(resourceName, "description"),
					resource.TestCheckNoResourceAttr(resourceName, "tags.#"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccDatadogEventPipeline_ReferenceTableLookup covers reference_table_lookup_processor.
// It needs a Reference Table named eventPipelineTestReferenceTable in the test org: the
// table name below is a placeholder. Create the table in the test org (or change the name
// to an existing one) before recording, or skip this test if the API rejects unknown tables.
func TestAccDatadogEventPipeline_ReferenceTableLookup(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_event_pipeline.ref_table"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogEventPipelineDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config:           testAccCheckDatadogEventPipelineReferenceTableConfig(uniq),
				ConfigPlanChecks: eventPipelineEmptyPlanChecks,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogEventPipelineExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(resourceName, "processors.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.reference_table_lookup_processor.name", "reference table lookup"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.reference_table_lookup_processor.source", "host"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.reference_table_lookup_processor.target", "host_owner"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.reference_table_lookup_processor.lookup_enrichment_table", eventPipelineTestReferenceTable),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccDatadogEventPipeline_InvalidProcessorEntries checks the plan-time validation of
// processors entries. These steps make no API calls.
func TestAccDatadogEventPipeline_InvalidProcessorEntries(t *testing.T) {
	t.Parallel()
	ctx, _, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogEventPipelineProcessorsConfig(uniq, `
	{
		service_remapper = { sources = ["app"] }
		status_remapper  = { sources = ["level"] }
	},`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Multiple\s+event\s+pipeline\s+processor\s+types`),
			},
			{
				Config:      testAccCheckDatadogEventPipelineProcessorsConfig(uniq, `{},`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Missing\s+event\s+pipeline\s+processor\s+type`),
			},
			{
				// An explicit empty list is rejected: omit processors instead.
				Config: fmt.Sprintf(`
resource "datadog_event_pipeline" "foo" {
	name       = "%s"
	is_enabled = false
	processors = []
}`, uniq),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`processors list must contain at least 1\s+elements`),
			},
			{
				// A blank VRL script is rejected before the API, which would return 400.
				Config: testAccCheckDatadogEventPipelineProcessorsConfig(uniq, `
	{
		vrl_processor = { script = " \n " }
	},`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must\s+contain\s+a\s+non-blank\s+character`),
			},
		},
	})
}

// TestAccDatadogEventPipeline_InvalidGrok checks that the API's 400 for an invalid grok rule
// is returned to the user. Unlike the plan-time checks, it needs a live or recorded run.
func TestAccDatadogEventPipeline_InvalidGrok(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogEventPipelineDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogEventPipelineProcessorsConfig(uniq, `
	{
		grok_parser = {
			grok = { match_rules = "bad rule %%%%{" }
		}
	},`),
				ExpectError: regexp.MustCompile(`(?i)error creating event pipeline[\s\S]*(400|invalid)`),
			},
		},
	})
}

// TestAccDatadogEventPipeline_VrlProcessor creates a pipeline with a VRL processor, updates
// its script, imports it and destroys it. VRL writes are gated per organization by the
// event-management-api-event-pipelines-vrl-processor flag: record it in an org that has the
// flag on, or the API returns 400.
func TestAccDatadogEventPipeline_VrlProcessor(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)
	resourceName := "datadog_event_pipeline.foo"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogEventPipelineDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				// A heredoc script ends with a newline, which must round-trip without a diff.
				Config: testAccCheckDatadogEventPipelineProcessorsConfig(uniq, `
	{
		vrl_processor = {
			name   = "vrl"
			script = <<-EOT
				.title = upcase(string!(.title))
				.custom.tf_acc_test = true
			EOT
		}
	},`),
				ConfigPlanChecks: eventPipelineEmptyPlanChecks,
				Check: resource.ComposeTestCheckFunc(
					testAccCheckDatadogEventPipelineExists(providers.frameworkProvider),
					resource.TestCheckResourceAttr(resourceName, "processors.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.vrl_processor.name", "vrl"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.vrl_processor.is_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "processors.0.vrl_processor.script", ".title = upcase(string!(.title))\n.custom.tf_acc_test = true\n"),
				),
			},
			{
				Config: testAccCheckDatadogEventPipelineProcessorsConfig(uniq, `
	{
		date_remapper = { sources = ["timestamp"] }
	},
	{
		vrl_processor = {
			name       = "vrl updated"
			is_enabled = true
			script     = "del(.custom.tf_acc_test)"
		}
	},`),
				ConfigPlanChecks: eventPipelineEmptyPlanChecks,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "processors.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.vrl_processor.name", "vrl updated"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.vrl_processor.is_enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "processors.1.vrl_processor.script", "del(.custom.tf_acc_test)"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccDatadogEventPipeline_InvalidVrl checks that the API's 400 for a VRL script that
// doesn't compile is returned to the user. Like TestAccDatadogEventPipeline_VrlProcessor, it
// needs an org with VRL enabled.
func TestAccDatadogEventPipeline_InvalidVrl(t *testing.T) {
	t.Parallel()
	ctx, providers, accProviders := testAccFrameworkMuxProviders(context.Background(), t)
	uniq := uniqueEntityName(ctx, t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: accProviders,
		CheckDestroy:             testAccCheckDatadogEventPipelineDestroy(providers.frameworkProvider),
		Steps: []resource.TestStep{
			{
				Config: testAccCheckDatadogEventPipelineProcessorsConfig(uniq, `
	{
		vrl_processor = { script = ".title = undefined_variable" }
	},`),
				// Compile errors come back as "[E<code>] ..." details. Matching the code, not
				// just the 400, keeps the test from passing on the 400 for orgs without VRL.
				ExpectError: regexp.MustCompile(`(?i)error\s+creating\s+event\s+pipeline[\s\S]*400\s+Bad\s+Request[\s\S]*\[E\d+\]`),
			},
		},
	})
}

const eventPipelineTestReferenceTable = "tf_acc_test_event_pipeline_reference_table"

// testAccCheckDatadogEventPipelineProcessorsConfig returns a test pipeline with the given
// processors entries. processors is part of the fmt.Sprintf format, so grok rules and
// templates in it must write `%%%%{` to get the HCL escape `%%{` (a literal `%{`).
func testAccCheckDatadogEventPipelineProcessorsConfig(name, processors string) string {
	return fmt.Sprintf(`
resource "datadog_event_pipeline" "foo" {
	name       = "%s"
	is_enabled = false
	filter = {
		query = "%s"
	}
	processors = [`+processors+`
	]
}`, name, eventPipelineTestNoMatchQuery)
}

// The processors below use `%%%%{`: fmt.Sprintf turns it into `%%{`, the HCL escape for a
// literal `%{`.

const eventPipelineTestGrokProcessor = `
	{
		grok_parser = {
			name       = "grok"
			is_enabled = true
			source     = "message"
			samples    = ["john logged in"]
			grok = {
				support_rules = "user %%%%{word:user.name}"
				match_rules   = "rule %%%%{user} logged in"
			}
		}
	},`

const eventPipelineTestAttributeRemapperProcessor = `
	{
		attribute_remapper = {
			name                 = "attribute remapper"
			is_enabled           = true
			sources              = ["env_tag"]
			source_type          = "tag"
			target               = "env"
			target_type          = "attribute"
			target_format        = "string"
			preserve_source      = true
			override_on_conflict = false
		}
	},`

const eventPipelineTestCategoryProcessor = `
	{
		category_processor = {
			name       = "category"
			is_enabled = true
			target     = "severity"
			categories = [
				{
					name   = "high"
					filter = { query = "@priority:P1" }
				},
				{
					name   = "low"
					filter = { query = "@priority:P5" }
				},
			]
		}
	},`

const eventPipelineTestAggregationKeyProcessor = `
	{
		aggregation_key_processor = {
			name               = "aggregation key"
			is_enabled         = true
			sources            = ["@check.name", "host"]
			overwrite_existing = true
		}
	},`

const eventPipelineTestArithmeticProcessor = `
	{
		arithmetic_processor = {
			name               = "arithmetic"
			is_enabled         = true
			expression         = "@duration * 1000"
			target             = "duration_ms"
			is_replace_missing = true
		}
	},`

const eventPipelineTestDateRemapperProcessor = `
	{
		date_remapper = {
			name       = "date remapper"
			is_enabled = true
			sources    = ["event_time"]
		}
	},`

const eventPipelineTestLookupProcessor = `
	{
		lookup_processor = {
			name           = "lookup"
			is_enabled     = true
			source         = "dc"
			target         = "region"
			lookup_table   = ["us1,us-east-1", "eu1,eu-west-1"]
			default_lookup = "unknown"
		}
	},`

const eventPipelineTestServiceRemapperProcessor = `
	{
		service_remapper = {
			name       = "service remapper"
			is_enabled = true
			sources    = ["app"]
		}
	},`

const eventPipelineTestStatusRemapperProcessor = `
	{
		status_remapper = {
			name       = "status remapper"
			is_enabled = true
			sources    = ["level"]
		}
	},`

const eventPipelineTestStringBuilderProcessor = `
	{
		string_builder_processor = {
			name               = "string builder"
			is_enabled         = true
			template           = "%%%%{host} is %%%%{status}"
			target             = "summary"
			is_replace_missing = true
		}
	},`

const eventPipelineTestHostRemapperProcessor = `
	{
		attribute_remapper = {
			name    = "host remapper"
			sources = ["hostname"]
			target  = "host"
		}
	},`

func testAccCheckDatadogEventPipelineAllTypesConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_event_pipeline" "foo" {
	name        = "%s"
	is_enabled  = false
	description = "Terraform acceptance test pipeline"
	tags        = ["team:tf-acc-test", "env:test"]
	filter = {
		query = "%s"
	}
	processors = [`+
		eventPipelineTestGrokProcessor+
		eventPipelineTestAttributeRemapperProcessor+
		eventPipelineTestCategoryProcessor+
		eventPipelineTestAggregationKeyProcessor+
		eventPipelineTestArithmeticProcessor+
		eventPipelineTestDateRemapperProcessor+
		eventPipelineTestLookupProcessor+
		eventPipelineTestServiceRemapperProcessor+
		eventPipelineTestStatusRemapperProcessor+
		eventPipelineTestStringBuilderProcessor+`
	]
}`, uniq, eventPipelineTestNoMatchQuery)
}

func testAccCheckDatadogEventPipelineAllTypesUpdatedConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_event_pipeline" "foo" {
	name        = "%s-updated"
	is_enabled  = false
	description = "Terraform acceptance test pipeline"
	tags        = ["team:tf-acc-test", "env:test"]
	filter = {
		query = "%s"
	}
	processors = [`+
		eventPipelineTestStatusRemapperProcessor+
		eventPipelineTestGrokProcessor+
		eventPipelineTestAttributeRemapperProcessor+
		eventPipelineTestCategoryProcessor+
		eventPipelineTestAggregationKeyProcessor+
		eventPipelineTestArithmeticProcessor+
		eventPipelineTestDateRemapperProcessor+
		eventPipelineTestServiceRemapperProcessor+
		eventPipelineTestStringBuilderProcessor+
		eventPipelineTestHostRemapperProcessor+`
	]
}`, uniq, eventPipelineTestNoMatchQuery)
}

func testAccCheckDatadogEventPipelineRFCA2Config(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_event_pipeline" "nagios" {
	name        = "%s"
	is_enabled  = false
	description = "Normalize Nagios alerts and group them by host and service"
	tags        = ["team:sre", "source:nagios"]
	filter = {
		query = "%s"
	}
	processors = [
		{
			grok_parser = {
				name    = "Parse check output"
				source  = "message"
				samples = ["CRITICAL - load average: 12.31, 10.02, 8.55"]
				grok = {
					support_rules = ""
					match_rules   = "nagios_check %%%%{word:check.state} - %%%%{data:check.output}"
				}
			}
		},
		{
			attribute_remapper = {
				name        = "check.state -> state"
				sources     = ["check.state"]
				source_type = "attribute"
				target      = "state"
				target_type = "attribute"
			}
		},
		{
			category_processor = {
				name   = "Severity"
				target = "severity"
				categories = [
					{ name = "high", filter = { query = "@state:CRITICAL" } },
					{ name = "low", filter = { query = "@state:(WARNING OR UNKNOWN)" } },
				]
			}
		},
		{
			aggregation_key_processor = {
				name               = "Group by host and service"
				sources            = ["host", "service", "@check.name"]
				overwrite_existing = false
			}
		},
	]
}`, uniq, eventPipelineTestNoMatchQuery)
}

// testAccCheckDatadogEventPipelineNoProcessorsConfig removes the processors, description and
// tags by omitting them: explicit empty values are rejected at plan time.
func testAccCheckDatadogEventPipelineNoProcessorsConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_event_pipeline" "nagios" {
	name       = "%s"
	is_enabled = false
	filter = {
		query = "%s"
	}
}`, uniq, eventPipelineTestNoMatchQuery)
}

func testAccCheckDatadogEventPipelineReferenceTableConfig(uniq string) string {
	return fmt.Sprintf(`
resource "datadog_event_pipeline" "ref_table" {
	name       = "%s"
	is_enabled = false
	filter = {
		query = "%s"
	}
	processors = [
		{
			reference_table_lookup_processor = {
				name                    = "reference table lookup"
				source                  = "host"
				target                  = "host_owner"
				lookup_enrichment_table = "%s"
			}
		},
	]
}`, uniq, eventPipelineTestNoMatchQuery, eventPipelineTestReferenceTable)
}

func testAccCheckDatadogEventPipelineExists(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		for _, r := range s.RootModule().Resources {
			if r.Type != "datadog_event_pipeline" {
				continue
			}
			_, httpResp, err := apiInstances.GetEventPipelinesApiV2().GetEventPipeline(auth, r.Primary.ID)
			if err != nil {
				return utils.TranslateClientError(err, httpResp, "error retrieving event pipeline")
			}
		}
		return nil
	}
}

func testAccCheckDatadogEventPipelineDestroy(accProvider *fwprovider.FrameworkProvider) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		apiInstances := accProvider.DatadogApiInstances
		auth := accProvider.Auth

		return utils.Retry(2, 10, func() error {
			for _, r := range s.RootModule().Resources {
				if r.Type != "datadog_event_pipeline" {
					continue
				}
				_, httpResp, err := apiInstances.GetEventPipelinesApiV2().GetEventPipeline(auth, r.Primary.ID)
				if err != nil {
					if httpResp != nil && httpResp.StatusCode == 404 {
						continue
					}
					return &utils.RetryableError{Prob: fmt.Sprintf("received an error retrieving event pipeline %s: %s", r.Primary.ID, err)}
				}
				return &utils.RetryableError{Prob: fmt.Sprintf("event pipeline %s still exists", r.Primary.ID)}
			}
			return nil
		})
	}
}
