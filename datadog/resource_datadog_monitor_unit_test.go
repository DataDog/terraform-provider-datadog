package datadog

import (
	"math"
	"testing"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV1"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
)

func TestBuildDataQualityMonitorOptions(t *testing.T) {
	tests := []struct {
		name string
		data map[string]interface{}
		want *datadogV1.MonitorFormulaAndFunctionDataQualityMonitorOptions
	}{
		{
			name: "no options set",
			data: map[string]interface{}{},
			want: nil,
		},
		{
			name: "empty values are ignored",
			data: map[string]interface{}{
				"custom_sql":       "",
				"custom_where":     "",
				"group_by_columns": []interface{}{},
				"sensitivity":      0.0,
			},
			want: nil,
		},
		{
			name: "sensitivity only",
			data: map[string]interface{}{"sensitivity": 2.5},
			want: func() *datadogV1.MonitorFormulaAndFunctionDataQualityMonitorOptions {
				o := datadogV1.NewMonitorFormulaAndFunctionDataQualityMonitorOptions()
				o.SetSensitivity(2.5)
				return o
			}(),
		},
		{
			name: "all options set",
			data: map[string]interface{}{
				"custom_sql":          "SELECT 1",
				"custom_where":        "database = 'production'",
				"group_by_columns":    []interface{}{"column1", "column2"},
				"crontab_override":    "0 0 * * *",
				"model_type_override": "freshness",
				"sensitivity":         4.0,
			},
			want: func() *datadogV1.MonitorFormulaAndFunctionDataQualityMonitorOptions {
				o := datadogV1.NewMonitorFormulaAndFunctionDataQualityMonitorOptions()
				o.SetCustomSql("SELECT 1")
				o.SetCustomWhere("database = 'production'")
				o.SetGroupByColumns([]string{"column1", "column2"})
				o.SetCrontabOverride("0 0 * * *")
				o.SetModelTypeOverride(datadogV1.MONITORFORMULAANDFUNCTIONDATAQUALITYMODELTYPEOVERRIDE_FRESHNESS)
				o.SetSensitivity(4.0)
				return o
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, buildDataQualityMonitorOptions(tt.data))
		})
	}
}

func TestBuildTerraformDataQualityMonitorVariablesRoundTrip(t *testing.T) {
	query := map[string]interface{}{
		"name":        "query1",
		"data_source": "data_quality_metrics",
		"measure":     "row_count",
		"filter":      "search for column where `database:production`",
		"monitor_options": []interface{}{map[string]interface{}{
			"sensitivity":         2.5,
			"model_type_override": "percentage",
		}},
	}

	definition := buildMonitorFormulaAndFunctionDataQualityQuery(query)
	terraformVariables := buildTerraformDataQualityMonitorVariables([]datadogV1.MonitorFormulaAndFunctionQueryDefinition{*definition})

	queries := terraformVariables[0]["data_quality_query"].([]map[string]interface{})
	options := queries[0]["monitor_options"].([]map[string]interface{})[0]

	assert.Equal(t, 2.5, *options["sensitivity"].(*float64))
	assert.Equal(t, datadogV1.MONITORFORMULAANDFUNCTIONDATAQUALITYMODELTYPEOVERRIDE_PERCENTAGE, *options["model_type_override"].(*datadogV1.MonitorFormulaAndFunctionDataQualityModelTypeOverride))
}

func TestBuildDataQualitySourceToTargetConfig(t *testing.T) {
	config := buildDataQualitySourceToTargetConfig(map[string]interface{}{
		"source": []interface{}{map[string]interface{}{
			"entity_id":        "src-entity",
			"entity_type":      "table",
			"custom_where":     "env = 'prod'",
			"group_by_columns": []interface{}{"env"},
		}},
		"target": []interface{}{map[string]interface{}{
			"entity_id":   "tgt-entity",
			"entity_type": "table",
		}},
		"diff_type":   "diff_percent",
		"entity_type": "table",
	})

	assert.Equal(t, datadogV1.MONITORFORMULAANDFUNCTIONDATAQUALITYDIFFTYPE_DIFF_PERCENT, config.GetDiffType())
	assert.Equal(t, "table", config.GetEntityType())

	source := config.GetSource()
	assert.Equal(t, "src-entity", source.GetEntityId())
	assert.Equal(t, "env = 'prod'", source.GetCustomWhere())
	assert.Equal(t, []string{"env"}, source.GetGroupByColumns())
	// Unset optionals stay absent rather than being written as empty values.
	assert.False(t, source.HasCustomSql())

	target := config.GetTarget()
	assert.Equal(t, "tgt-entity", target.GetEntityId())
	assert.False(t, target.HasCustomWhere())
	assert.False(t, target.HasGroupByColumns())
}

func TestBuildDataQualityModelConfiguration(t *testing.T) {
	tests := []struct {
		name string
		data map[string]interface{}
		want func(*datadogV1.MonitorFormulaAndFunctionDataQualityModelConfiguration)
	}{
		{
			name: "all fields set",
			data: map[string]interface{}{
				"auto_resolve_days":         7,
				"enable_flatline_detection": true,
				"function":                  "DIFF",
				"min_lower_bound_size":      10.0,
				"min_upper_bound_size":      20.0,
				"model_bounds_override":     "UPPER_ONLY",
			},
			want: func(c *datadogV1.MonitorFormulaAndFunctionDataQualityModelConfiguration) {
				assert.Equal(t, int32(7), c.GetAutoResolveDays())
				assert.True(t, c.GetEnableFlatlineDetection())
				assert.Equal(t, datadogV1.MONITORFORMULAANDFUNCTIONDATAQUALITYDIFFFUNCTION_DIFF, c.GetFunction())
				assert.Equal(t, 10.0, c.GetMinLowerBoundSize())
				assert.Equal(t, 20.0, c.GetMinUpperBoundSize())
				assert.Equal(t, datadogV1.MONITORFORMULAANDFUNCTIONDATAQUALITYMODELBOUNDSOVERRIDE_UPPER_ONLY, c.GetModelBoundsOverride())
			},
		},
		{
			// enable_flatline_detection is schema-defaulted to true, so an explicit
			// false is a real setting and must survive rather than read as unset.
			name: "flatline detection explicitly disabled",
			data: map[string]interface{}{"enable_flatline_detection": false},
			want: func(c *datadogV1.MonitorFormulaAndFunctionDataQualityModelConfiguration) {
				assert.True(t, c.HasEnableFlatlineDetection())
				assert.False(t, c.GetEnableFlatlineDetection())
			},
		},
		{
			name: "zero valued numerics are treated as unset",
			data: map[string]interface{}{
				"auto_resolve_days":    0,
				"min_lower_bound_size": 0.0,
				"min_upper_bound_size": 0.0,
			},
			want: func(c *datadogV1.MonitorFormulaAndFunctionDataQualityModelConfiguration) {
				assert.False(t, c.HasAutoResolveDays())
				assert.False(t, c.HasMinLowerBoundSize())
				assert.False(t, c.HasMinUpperBoundSize())
			},
		},
		{
			// Terraform's TypeInt is a platform int, so a value past int32 must be
			// dropped rather than wrapped round to a negative day count.
			name: "auto_resolve_days beyond int32 does not wrap",
			data: map[string]interface{}{"auto_resolve_days": math.MaxInt32 + 1},
			want: func(c *datadogV1.MonitorFormulaAndFunctionDataQualityModelConfiguration) {
				assert.False(t, c.HasAutoResolveDays())
			},
		},
		{
			name: "auto_resolve_days at the int32 boundary is kept",
			data: map[string]interface{}{"auto_resolve_days": math.MaxInt32},
			want: func(c *datadogV1.MonitorFormulaAndFunctionDataQualityModelConfiguration) {
				assert.Equal(t, int32(math.MaxInt32), c.GetAutoResolveDays())
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.want(buildDataQualityModelConfiguration(tt.data))
		})
	}
}

func TestBuildTerraformDataQualityMonitorOptionsRoundTrip(t *testing.T) {
	query := map[string]interface{}{
		"name":        "query1",
		"data_source": "data_quality_metrics",
		"measure":     "row_count",
		"filter":      "search for column where `database:production`",
		"monitor_options": []interface{}{map[string]interface{}{
			"source_to_target_config": []interface{}{map[string]interface{}{
				"source":      []interface{}{map[string]interface{}{"entity_id": "src", "entity_type": "table"}},
				"target":      []interface{}{map[string]interface{}{"entity_id": "tgt", "entity_type": "table"}},
				"diff_type":   "absolute",
				"entity_type": "table",
			}},
			"model_configuration": []interface{}{map[string]interface{}{
				"auto_resolve_days":         7,
				"enable_flatline_detection": false,
			}},
		}},
	}

	definition := buildMonitorFormulaAndFunctionDataQualityQuery(query)
	terraformVariables := buildTerraformDataQualityMonitorVariables([]datadogV1.MonitorFormulaAndFunctionQueryDefinition{*definition})

	queries := terraformVariables[0]["data_quality_query"].([]map[string]interface{})
	options := queries[0]["monitor_options"].([]map[string]interface{})[0]

	sourceToTarget := options["source_to_target_config"].([]map[string]interface{})[0]
	assert.Equal(t, datadogV1.MONITORFORMULAANDFUNCTIONDATAQUALITYDIFFTYPE_ABSOLUTE, *sourceToTarget["diff_type"].(*datadogV1.MonitorFormulaAndFunctionDataQualityDiffType))
	source := sourceToTarget["source"].([]map[string]interface{})[0]
	assert.Equal(t, "src", *source["entity_id"].(*string))

	modelConfiguration := options["model_configuration"].([]map[string]interface{})[0]
	assert.Equal(t, int32(7), *modelConfiguration["auto_resolve_days"].(*int32))
	assert.False(t, *modelConfiguration["enable_flatline_detection"].(*bool))
}

func TestMonitorMetricQueryVariableRead(t *testing.T) {
	q1 := map[string]interface{}{"data_source": "metrics", "name": "q1", "query": "avg:system.cpu.user{*}"}
	q2 := map[string]interface{}{"data_source": "cloud_cost", "name": "q2", "query": "sum:aws.cost{*}", "aggregator": "sum"}
	// Legacy cost-monitor config: cloud_cost_query with a metrics source is sent as the metric type.
	q3 := map[string]interface{}{"data_source": "metrics", "name": "q3", "query": "sum:system.cpu.user{*}", "aggregator": "sum"}
	assert.NotNil(t, buildMonitorFormulaAndFunctionCloudCostQuery(q3).MonitorFormulaAndFunctionMetricQueryDefinition)

	out := buildTerraformMonitorVariables([]datadogV1.MonitorFormulaAndFunctionQueryDefinition{
		*buildMonitorFormulaAndFunctionMetricQuery(q1), *buildMonitorFormulaAndFunctionCloudCostQuery(q2),
	})
	assert.Equal(t, []map[string]interface{}{q1}, out[0]["metric_query"])
	assert.Equal(t, []map[string]interface{}{q2}, out[0]["cloud_cost_query"])

	out = buildTerraformCostMonitorVariables([]datadogV1.MonitorFormulaAndFunctionQueryDefinition{
		*buildMonitorFormulaAndFunctionCloudCostQuery(q2), *buildMonitorFormulaAndFunctionCloudCostQuery(q3),
	})
	assert.Equal(t, []map[string]interface{}{{"cloud_cost_query": []map[string]interface{}{q2, q3}}}, out)
}

func TestMonitorRequireFullWindowDefault(t *testing.T) {
	s := resourceDatadogMonitor().SchemaMap()["require_full_window"]
	assert.Equal(t, false, s.Default)
	assert.False(t, s.Computed)

	base := map[string]interface{}{"name": "n", "type": "metric alert", "query": "avg(last_5m):avg:system.cpu.user{*} > 1", "message": "m"}
	build := func(extra map[string]interface{}) bool {
		raw := map[string]interface{}{}
		for k, v := range base {
			raw[k] = v
		}
		for k, v := range extra {
			raw[k] = v
		}
		d := schema.TestResourceDataRaw(t, resourceDatadogMonitor().SchemaMap(), raw)
		m, _ := buildMonitorStruct(d)
		v, ok := m.Options.GetRequireFullWindowOk()
		assert.True(t, ok)
		return *v
	}
	assert.False(t, build(nil), "omitted")
	assert.True(t, build(map[string]interface{}{"require_full_window": true}), "explicit true")
	assert.False(t, build(map[string]interface{}{
		"require_full_window": true,
		"scheduling_options": []interface{}{map[string]interface{}{
			"custom_schedule": []interface{}{map[string]interface{}{
				"recurrence": []interface{}{map[string]interface{}{"rrule": "FREQ=DAILY;INTERVAL=1", "timezone": "UTC", "start": "2023-11-10T12:31:00"}},
			}},
		}},
	}), "custom_schedule")
}

// A job duration monitor's variable is a data quality query, so a data-jobs
// monitor must read it back as data_quality_query rather than dropping it.
func TestBuildTerraformDataJobsMonitorVariablesDurationQuery(t *testing.T) {
	duration := buildMonitorFormulaAndFunctionDataQualityQuery(map[string]interface{}{
		"name":        "run_query",
		"data_source": "data_quality_metrics",
		"measure":     "duration",
		"filter":      "search for databricks_job",
		"group_by":    []interface{}{"name", "workspace_name", "entity_id"},
	})

	terraformVariables := buildTerraformDataJobsMonitorVariables([]datadogV1.MonitorFormulaAndFunctionQueryDefinition{*duration})

	assert.Len(t, terraformVariables, 1)
	assert.NotContains(t, terraformVariables[0], "data_jobs_query")
	queries := terraformVariables[0]["data_quality_query"].([]map[string]interface{})
	if assert.Len(t, queries, 1) {
		assert.Equal(t, "duration", *queries[0]["measure"].(*string))
		assert.Equal(t, "search for databricks_job", *queries[0]["filter"].(*string))
	}
}

func TestBuildMonitorFormulaAndFunctionDataJobsQuery(t *testing.T) {
	base := func() map[string]interface{} {
		return map[string]interface{}{
			"name":          "run_query",
			"jobs_query":    "search for databricks_job",
			"job_type":      "databricks.job",
			"query_dialect": "aastra",
		}
	}

	t.Run("run_filter and alert_on_every_failure round trip", func(t *testing.T) {
		data := base()
		data["run_filter"] = "env:prod"
		data["monitor_options"] = []interface{}{map[string]interface{}{"alert_on_every_failure": true}}

		def := buildMonitorFormulaAndFunctionDataJobsQuery(data).MonitorFormulaAndFunctionDataJobsQueryDefinition
		assert.Equal(t, "env:prod", def.GetRunFilter())
		opts := def.GetMonitorOptions()
		assert.True(t, opts.GetAlertOnEveryFailure())

		state := buildTerraformDataJobsQuery(def)
		assert.Equal(t, "env:prod", *state["run_filter"].(*string))
		options := state["monitor_options"].([]map[string]interface{})[0]
		assert.True(t, *options["alert_on_every_failure"].(*bool))
	})

	// SDKv2 reads an unset bool as false, so a declared block always sends its
	// value; otherwise `alert_on_every_failure = false` would never reach state.
	t.Run("explicit false is sent", func(t *testing.T) {
		data := base()
		data["monitor_options"] = []interface{}{map[string]interface{}{"alert_on_every_failure": false}}

		def := buildMonitorFormulaAndFunctionDataJobsQuery(data).MonitorFormulaAndFunctionDataJobsQueryDefinition
		opts := def.GetMonitorOptions()
		assert.True(t, opts.HasAlertOnEveryFailure())
		assert.False(t, opts.GetAlertOnEveryFailure())
	})

	t.Run("optional fields are omitted when unset", func(t *testing.T) {
		data := base()
		data["run_filter"] = ""

		def := buildMonitorFormulaAndFunctionDataJobsQuery(data).MonitorFormulaAndFunctionDataJobsQueryDefinition
		assert.False(t, def.HasRunFilter())
		assert.False(t, def.HasMonitorOptions())

		state := buildTerraformDataJobsQuery(def)
		assert.NotContains(t, state, "run_filter")
		assert.NotContains(t, state, "monitor_options")
	})
}

func TestBuildTerraformDataQualityQueryJobDurationRoundTrip(t *testing.T) {
	query := map[string]interface{}{
		"name":           "run_query",
		"data_source":    "data_quality_metrics",
		"schema_version": "0.0.1",
		"measure":        "duration",
		"filter":         "search for databricks_job",
		"run_filter":     "env:prod",
		"group_by":       []interface{}{"name", "workspace_name", "entity_id"},
		"monitor_options": []interface{}{map[string]interface{}{
			"detection_type":   "anomaly",
			"consecutive_runs": 2,
		}},
	}

	def := buildMonitorFormulaAndFunctionDataQualityQuery(query).MonitorFormulaAndFunctionDataQualityQueryDefinition
	assert.Equal(t, "env:prod", def.GetRunFilter())
	opts := def.GetMonitorOptions()
	assert.Equal(t, datadogV1.MONITORFORMULAANDFUNCTIONDATAQUALITYDETECTIONTYPE_ANOMALY, opts.GetDetectionType())
	assert.Equal(t, int64(2), opts.GetConsecutiveRuns())

	state := buildTerraformDataQualityQuery(def)
	assert.Equal(t, "env:prod", *state["run_filter"].(*string))
	options := state["monitor_options"].([]map[string]interface{})[0]
	assert.Equal(t, datadogV1.MONITORFORMULAANDFUNCTIONDATAQUALITYDETECTIONTYPE_ANOMALY, *options["detection_type"].(*datadogV1.MonitorFormulaAndFunctionDataQualityDetectionType))
	assert.Equal(t, int64(2), *options["consecutive_runs"].(*int64))
}
