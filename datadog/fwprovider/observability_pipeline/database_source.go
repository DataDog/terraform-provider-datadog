package observability_pipeline

import (
	datadogV2 "github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// DatabaseSourceModel represents the Terraform model for the database source configuration
type DatabaseSourceModel struct {
	MaxConnections types.Int64                 `tfsdk:"max_connections"`
	Engine         []DatabaseSourceEngineModel `tfsdk:"engine"`
	Query          []DatabaseSourceQueryModel  `tfsdk:"query"`
}

// DatabaseSourceEngineModel represents the database the source connects to
type DatabaseSourceEngineModel struct {
	Type                types.String                    `tfsdk:"type"`
	ConnectionStringKey types.String                    `tfsdk:"connection_string_key"`
	Auth                []DatabaseSourceEngineAuthModel `tfsdk:"auth"`
}

// DatabaseSourceEngineAuthModel represents how the source authenticates to Microsoft SQL Server
type DatabaseSourceEngineAuthModel struct {
	Strategy   types.String                 `tfsdk:"strategy"`
	Credential []AzureDataExplorerAuthModel `tfsdk:"credential"`
}

// DatabaseSourceQueryModel represents a scheduled SQL query
type DatabaseSourceQueryModel struct {
	Name      types.String                        `tfsdk:"name"`
	FilePath  types.String                        `tfsdk:"file_path"`
	Schedule  types.String                        `tfsdk:"schedule"`
	Execution []DatabaseSourceQueryExecutionModel `tfsdk:"execution"`
}

// DatabaseSourceQueryExecutionModel represents how a query runs and where it resumes between executions
type DatabaseSourceQueryExecutionModel struct {
	Mode       types.String `tfsdk:"mode"`
	Column     types.String `tfsdk:"column"`
	StartValue types.String `tfsdk:"start_value"`
}

// ExpandDatabaseSource converts the Terraform model to the Datadog API model
func ExpandDatabaseSource(src *DatabaseSourceModel, id string) datadogV2.ObservabilityPipelineConfigSourceItem {
	s := datadogV2.NewObservabilityPipelineDatabaseSourceWithDefaults()
	s.SetId(id)
	if !src.MaxConnections.IsNull() {
		s.SetMaxConnections(src.MaxConnections.ValueInt64())
	}

	if len(src.Engine) > 0 {
		e := src.Engine[0]
		engine := datadogV2.NewObservabilityPipelineDatabaseSourceEngineWithDefaults()
		engine.SetType(datadogV2.ObservabilityPipelineDatabaseSourceEngineType(e.Type.ValueString()))
		if !e.ConnectionStringKey.IsNull() {
			engine.SetConnectionStringKey(e.ConnectionStringKey.ValueString())
		}
		if len(e.Auth) > 0 {
			a := e.Auth[0]
			auth := datadogV2.NewObservabilityPipelineDatabaseSourceEngineAuthWithDefaults()
			auth.SetStrategy(datadogV2.ObservabilityPipelineDatabaseSourceEngineAuthStrategy(a.Strategy.ValueString()))
			if len(a.Credential) > 0 {
				// The credential reuses the Azure Data Explorer auth variants, so both oneOf wrappers share a layout.
				if cred := expandAzureDataExplorerAuth(a.Credential[0]); cred != nil {
					auth.SetCredential(datadogV2.ObservabilityPipelineDatabaseSourceEngineAuthCredential(*cred))
				}
			}
			engine.SetAuth(*auth)
		}
		s.SetEngine(*engine)
	}

	queries := make([]datadogV2.ObservabilityPipelineDatabaseSourceQuery, 0, len(src.Query))
	for _, q := range src.Query {
		query := datadogV2.NewObservabilityPipelineDatabaseSourceQueryWithDefaults()
		query.SetName(q.Name.ValueString())
		query.SetFilePath(q.FilePath.ValueString())
		query.SetSchedule(q.Schedule.ValueString())
		if len(q.Execution) > 0 {
			x := q.Execution[0]
			execution := datadogV2.NewObservabilityPipelineDatabaseSourceQueryExecutionWithDefaults()
			execution.SetMode(datadogV2.ObservabilityPipelineDatabaseSourceQueryExecutionMode(x.Mode.ValueString()))
			if !x.Column.IsNull() {
				execution.SetColumn(x.Column.ValueString())
			}
			if !x.StartValue.IsNull() {
				execution.SetStartValue(x.StartValue.ValueString())
			}
			query.SetExecution(*execution)
		}
		queries = append(queries, *query)
	}
	s.SetQueries(queries)

	return datadogV2.ObservabilityPipelineConfigSourceItem{
		ObservabilityPipelineDatabaseSource: s,
	}
}

// FlattenDatabaseSource converts the Datadog API model to the Terraform model
func FlattenDatabaseSource(src *datadogV2.ObservabilityPipelineDatabaseSource) *DatabaseSourceModel {
	if src == nil {
		return nil
	}

	e := src.GetEngine()
	engine := DatabaseSourceEngineModel{
		Type:                types.StringValue(string(e.GetType())),
		ConnectionStringKey: types.StringPointerValue(e.ConnectionStringKey),
	}
	if e.Auth != nil {
		auth := DatabaseSourceEngineAuthModel{
			Strategy: types.StringValue(string(e.Auth.GetStrategy())),
		}
		if cred := flattenAzureDataExplorerAuth((*datadogV2.ObservabilityPipelineAzureDataExplorerDestinationAuth)(e.Auth.Credential)); cred != nil {
			auth.Credential = []AzureDataExplorerAuthModel{*cred}
		}
		engine.Auth = []DatabaseSourceEngineAuthModel{auth}
	}

	out := &DatabaseSourceModel{
		MaxConnections: types.Int64PointerValue(src.MaxConnections),
		Engine:         []DatabaseSourceEngineModel{engine},
	}
	for _, q := range src.GetQueries() {
		x := q.GetExecution()
		out.Query = append(out.Query, DatabaseSourceQueryModel{
			Name:     types.StringValue(q.GetName()),
			FilePath: types.StringValue(q.GetFilePath()),
			Schedule: types.StringValue(q.GetSchedule()),
			Execution: []DatabaseSourceQueryExecutionModel{{
				Mode:       types.StringValue(string(x.GetMode())),
				Column:     types.StringPointerValue(x.Column),
				StartValue: types.StringPointerValue(x.StartValue),
			}},
		})
	}

	return out
}

// DatabaseSourceSchema returns the schema for the database source
func DatabaseSourceSchema() schema.ListNestedBlock {
	return schema.ListNestedBlock{
		Description: "The `database` source runs SQL queries against a MySQL or Microsoft SQL Server database on a schedule and emits each returned row as a log event.",
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"max_connections": schema.Int64Attribute{
					Optional:    true,
					Description: "Size of the connection pool shared by all queries. Defaults to the number of queries, up to 50. Requires Worker version 2.27 or later.",
					Validators: []validator.Int64{
						int64validator.Between(1, 50),
					},
				},
			},
			Blocks: map[string]schema.Block{
				"engine": schema.ListNestedBlock{
					Description: "The database to connect to.",
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"type": schema.StringAttribute{
								Required:    true,
								Description: "The database engine. `mssql` covers Microsoft SQL Server, Azure SQL Database, and Azure SQL Managed Instance, and requires Worker version 2.27 or later.",
								Validators: []validator.String{
									stringvalidator.OneOf("mysql", "mssql"),
								},
							},
							"connection_string_key": schema.StringAttribute{
								Optional:    true,
								Description: "Name of the environment variable or secret that holds the database connection string. For `mssql`, use an ADO.NET connection string. Defaults to `SOURCE_DATABASE_CONNECTION_STRING`.",
							},
						},
						Blocks: map[string]schema.Block{
							"auth": schema.ListNestedBlock{
								Description: "How the source authenticates to Microsoft SQL Server. Required when `type` is `mssql`, and not allowed for other engines.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"strategy": schema.StringAttribute{
											Required:    true,
											Description: "The authentication strategy. `sql` uses SQL Server authentication, with `User ID` and `Password` in the connection string. `entra_id` uses Microsoft Entra ID authentication with `credential`, and the connection string must not contain `User ID` or `Password`.",
											Validators: []validator.String{
												stringvalidator.OneOf("sql", "entra_id"),
											},
										},
									},
									Blocks: map[string]schema.Block{
										"credential": schema.ListNestedBlock{
											Description: "Azure credential used to get Microsoft Entra ID tokens. Required when `strategy` is `entra_id`, and not allowed when `strategy` is `sql`. Exactly one of `azure_cli`, `client_secret`, `client_certificate`, `managed_identity`, `managed_identity_client_assertion`, or `workload_identity` must be specified.",
											NestedObject: schema.NestedBlockObject{
												Blocks: azureCredentialBlocks(),
											},
											Validators: []validator.List{
												listvalidator.SizeAtMost(1),
											},
										},
									},
								},
								Validators: []validator.List{
									listvalidator.SizeAtMost(1),
								},
							},
						},
					},
					Validators: []validator.List{
						listvalidator.IsRequired(),
						listvalidator.SizeAtMost(1),
					},
				},
				"query": schema.ListNestedBlock{
					Description: "The queries to run. Query names must be unique within the source. More than one query requires Worker version 2.27 or later.",
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							"name": schema.StringAttribute{
								Required:    true,
								Description: "The name of the query. Only alphanumeric characters, underscores, and hyphens are allowed.",
							},
							"file_path": schema.StringAttribute{
								Required:    true,
								Description: "Relative path to the `.sql` file that holds the query, resolved under the Worker's configuration directory.",
							},
							"schedule": schema.StringAttribute{
								Required:    true,
								Description: "A 5-field cron expression (minute hour day month weekday), in UTC, for when to run the query.",
							},
						},
						Blocks: map[string]schema.Block{
							"execution": schema.ListNestedBlock{
								Description: "How the query runs and where it resumes between executions.",
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										"mode": schema.StringAttribute{
											Required:    true,
											Description: "The execution mode. `batch` runs the same query on each execution and returns all results. `incremental` runs a parameterized query that returns only rows past a stored checkpoint; the query must include a placeholder for the checkpoint value (`?` for MySQL, `@P1` for Microsoft SQL Server) and an `ORDER BY` clause on `column`.",
											Validators: []validator.String{
												stringvalidator.OneOf("batch", "incremental"),
											},
										},
										"column": schema.StringAttribute{
											Optional:    true,
											Description: "Column used to track new rows, such as an auto-incrementing ID or a timestamp. Required when `mode` is `incremental`.",
										},
										"start_value": schema.StringAttribute{
											Optional:    true,
											Description: "Checkpoint value to start querying from when no checkpoint is stored. Required when `mode` is `incremental`. Changing `start_value` or `column` discards the stored checkpoint.",
										},
									},
								},
								Validators: []validator.List{
									listvalidator.IsRequired(),
									listvalidator.SizeAtMost(1),
								},
							},
						},
					},
					Validators: []validator.List{
						listvalidator.IsRequired(),
						listvalidator.SizeAtMost(1000),
					},
				},
			},
		},
		Validators: []validator.List{
			listvalidator.SizeAtMost(1),
		},
	}
}
