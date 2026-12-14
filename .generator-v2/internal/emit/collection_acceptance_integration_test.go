//go:build integration

package emit

// collectionAcceptanceTestSource is overlaid into datadog/fwprovider next to
// the generated collection_widget probe (see
// collection_integration_test.go) and drives that generated resource through
// the real Terraform CLI with terraform-plugin-testing, against an in-memory
// API. It covers what a datadog/tests acceptance test would, for collection
// shapes no shipped generated resource uses yet:
//
//   - collections whose value is unknown at plan time because it comes from
//     another resource's attribute, both as a whole collection
//     (terraform_data output) and as one element (another widget's id);
//   - Optional and Computed collections left unset, one the API fills with a
//     default (like supported_operations on the AI Gateway provider) and one
//     the API leaves empty.
//
// Every apply must succeed and the refreshed plan after it must be empty, the
// equivalent of terraform plan -detailed-exitcode returning 0.
//
// Like the caller-assigned identity fixture, it uses the Terraform CLI from
// TF_ACC_TERRAFORM_PATH or PATH; no Datadog credentials are needed.
const collectionAcceptanceTestSource = `package fwprovider

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	datadogV2 "github.com/terraform-providers/terraform-provider-datadog/datadog/fwprovider/zz_tfgen_collection_stub"
	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

// collectionAcceptanceProvider registers the generated resource through the
// production FrameworkResourceWrapper, so the type name gets the datadog_
// prefix and the schema the same enrichment as in the real provider.
type collectionAcceptanceProvider struct{}

func (p *collectionAcceptanceProvider) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) {
	r.TypeName = "datadog_"
}
func (p *collectionAcceptanceProvider) Schema(context.Context, provider.SchemaRequest, *provider.SchemaResponse) {
}
func (p *collectionAcceptanceProvider) Configure(_ context.Context, _ provider.ConfigureRequest, r *provider.ConfigureResponse) {
	fp := &FrameworkProvider{
		DatadogApiInstances: &utils.ApiInstances{},
		Auth:                context.Background(),
	}
	r.ResourceData = fp
	r.DataSourceData = fp
}
func (p *collectionAcceptanceProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource {
		inner := NewDatadogCollectionWidgetResource()
		return NewFrameworkResourceWrapper(&inner)
	}}
}
func (p *collectionAcceptanceProvider) DataSources(context.Context) []func() datasource.DataSource {
	return nil
}

// fakeCollectionWidgets is the in-memory API. Like supported_operations, an
// omitted operation_set is filled with a server default; window_map is
// returned only when sent.
type fakeCollectionWidgets struct {
	mu      sync.Mutex
	nextID  int
	stored  map[string]datadogV2.CollectionWidgetAttributes
	creates map[string]datadogV2.CollectionWidgetAttributes
	updates map[string]datadogV2.CollectionWidgetAttributes
}

func (f *fakeCollectionWidgets) api() *datadogV2.CollectionWidgetsApi {
	notFound := func() (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNotFound}, fmt.Errorf("404 Not Found")
	}
	withDefaults := func(a datadogV2.CollectionWidgetAttributes) datadogV2.CollectionWidgetAttributes {
		if a.OperationSet == nil {
			a.OperationSet = &[]datadogV2.CollectionOperation{datadogV2.COLLECTIONOPERATION_READ}
		}
		return a
	}
	respond := func(id string, a datadogV2.CollectionWidgetAttributes) datadogV2.CollectionWidgetResponse {
		return datadogV2.CollectionWidgetResponse{Data: &datadogV2.CollectionWidgetData{Id: &id, Attributes: &a}}
	}
	return &datadogV2.CollectionWidgetsApi{
		OnCreate: func(_ context.Context, req datadogV2.CollectionWidgetCreateRequest) (datadogV2.CollectionWidgetResponse, *http.Response, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.nextID++
			id := fmt.Sprintf("w-%d", f.nextID)
			f.creates[id] = *req.Data.Attributes
			f.stored[id] = withDefaults(*req.Data.Attributes)
			return respond(id, f.stored[id]), &http.Response{StatusCode: http.StatusCreated}, nil
		},
		OnGet: func(_ context.Context, id string) (datadogV2.CollectionWidgetResponse, *http.Response, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			a, ok := f.stored[id]
			if !ok {
				httpResp, err := notFound()
				return datadogV2.CollectionWidgetResponse{}, httpResp, err
			}
			return respond(id, a), &http.Response{StatusCode: http.StatusOK}, nil
		},
		OnUpdate: func(_ context.Context, id string, req datadogV2.CollectionWidgetUpdateRequest) (datadogV2.CollectionWidgetResponse, *http.Response, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if _, ok := f.stored[id]; !ok {
				httpResp, err := notFound()
				return datadogV2.CollectionWidgetResponse{}, httpResp, err
			}
			f.updates[id] = *req.Data.Attributes
			f.stored[id] = withDefaults(*req.Data.Attributes)
			return respond(id, f.stored[id]), &http.Response{StatusCode: http.StatusOK}, nil
		},
		OnDelete: func(_ context.Context, id string) (*http.Response, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if _, ok := f.stored[id]; !ok {
				return notFound()
			}
			delete(f.stored, id)
			return &http.Response{StatusCode: http.StatusNoContent}, nil
		},
	}
}

func collectionAcceptanceConfig(priorities, uuids, times, op string) string {
	return fmt.Sprintf(` + "`" + `
resource "terraform_data" "src" {
  input = {
    priorities = %s
    uuids      = %s
    times      = %s
    op         = %q
  }
}

resource "datadog_collection_widget" "upstream" {
  name         = "upstream"
  required_ops = ["read"]
}

resource "datadog_collection_widget" "test" {
  name         = "probe"
  required_ops = ["write"]

  # Whole collections unknown at plan time: terraform_data's output is only
  # known after apply.
  priority_list = terraform_data.src.output.priorities
  set_uuid      = terraform_data.src.output.uuids
  list_time     = terraform_data.src.output.times

  # One unknown element inside an otherwise known collection.
  plain_set      = [datadog_collection_widget.upstream.id, "alpha"]
  operation_list = ["read", terraform_data.src.output.op]

  # operation_set and window_map are Optional and Computed and left unset:
  # the API defaults operation_set and returns no window_map.
}
` + "`" + `, priorities, uuids, times, op)
}

func TestCollectionTerraformAcceptance(t *testing.T) {
	fake := &fakeCollectionWidgets{
		stored:  map[string]datadogV2.CollectionWidgetAttributes{},
		creates: map[string]datadogV2.CollectionWidgetAttributes{},
		updates: map[string]datadogV2.CollectionWidgetAttributes{},
	}
	datadogV2.FakeCollectionWidgetsApi = fake.api()
	t.Cleanup(func() { datadogV2.FakeCollectionWidgetsApi = nil })

	const (
		u1 = "550e8400-e29b-41d4-a716-446655440000"
		u2 = "550e8400-e29b-41d4-a716-446655440001"
		t1 = "2025-01-02T03:04:05Z"
		t2 = "2025-06-07T08:09:10.123456Z"
	)
	const res = "datadog_collection_widget.test"

	// apiState checks what the in-memory API received for the probe widget:
	// typed SDK enums, parsed UUIDs and times, and nothing sent for the unset
	// Optional and Computed collections on create.
	apiState := func(check func(id string, create, update, stored datadogV2.CollectionWidgetAttributes) error) tfresource.TestCheckFunc {
		return func(s *terraform.State) error {
			rs, ok := s.RootModule().Resources[res]
			if !ok {
				return fmt.Errorf("%s not in state", res)
			}
			id := rs.Primary.ID
			fake.mu.Lock()
			defer fake.mu.Unlock()
			return check(id, fake.creates[id], fake.updates[id], fake.stored[id])
		}
	}

	tfresource.UnitTest(t, tfresource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"datadog": providerserver.NewProtocol6WithError(&collectionAcceptanceProvider{}),
		},
		CheckDestroy: func(*terraform.State) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if len(fake.stored) != 0 {
				return fmt.Errorf("widgets left after destroy: %v", fake.stored)
			}
			return nil
		},
		Steps: []tfresource.TestStep{
			{
				Config: collectionAcceptanceConfig("[3, 1]", fmt.Sprintf("[%q]", u1), fmt.Sprintf("[%q]", t1), "write"),
				ConfigPlanChecks: tfresource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(res, plancheck.ResourceActionCreate),
						plancheck.ExpectUnknownValue(res, tfjsonpath.New("priority_list")),
						plancheck.ExpectUnknownValue(res, tfjsonpath.New("set_uuid")),
						plancheck.ExpectUnknownValue(res, tfjsonpath.New("list_time")),
						plancheck.ExpectUnknownValue(res, tfjsonpath.New("operation_set")),
						plancheck.ExpectUnknownValue(res, tfjsonpath.New("window_map")),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(res, "priority_list.#", "2"),
					tfresource.TestCheckResourceAttr(res, "priority_list.0", "3"),
					tfresource.TestCheckResourceAttr(res, "priority_list.1", "1"),
					tfresource.TestCheckTypeSetElemAttr(res, "set_uuid.*", u1),
					tfresource.TestCheckResourceAttr(res, "list_time.0", t1),
					tfresource.TestCheckTypeSetElemAttrPair(res, "plain_set.*", "datadog_collection_widget.upstream", "id"),
					tfresource.TestCheckTypeSetElemAttr(res, "plain_set.*", "alpha"),
					tfresource.TestCheckResourceAttr(res, "operation_list.1", "write"),
					// The API default lands in state for the unset Optional and
					// Computed set; the unset map the API never returns stays null.
					tfresource.TestCheckResourceAttr(res, "operation_set.#", "1"),
					tfresource.TestCheckTypeSetElemAttr(res, "operation_set.*", "read"),
					tfresource.TestCheckNoResourceAttr(res, "window_map.%"),
					apiState(func(id string, create, _, _ datadogV2.CollectionWidgetAttributes) error {
						if create.OperationSet != nil || create.WindowMap != nil {
							return fmt.Errorf("unset Optional and Computed collections must not be sent: operation_set=%v window_map=%v", create.OperationSet, create.WindowMap)
						}
						if create.PriorityList == nil || !reflect.DeepEqual(*create.PriorityList, []datadogV2.CollectionPriority{datadogV2.COLLECTIONPRIORITY_HIGH, datadogV2.COLLECTIONPRIORITY_LOW}) {
							return fmt.Errorf("create priority_list = %v", create.PriorityList)
						}
						if create.SetUuid == nil || !reflect.DeepEqual(*create.SetUuid, []uuid.UUID{uuid.MustParse(u1)}) {
							return fmt.Errorf("create set_uuid = %v", create.SetUuid)
						}
						want, _ := time.Parse(time.RFC3339, t1)
						if create.ListTime == nil || len(*create.ListTime) != 1 || !(*create.ListTime)[0].Equal(want) {
							return fmt.Errorf("create list_time = %v", create.ListTime)
						}
						if create.OperationList == nil || !reflect.DeepEqual(*create.OperationList, []datadogV2.CollectionOperation{datadogV2.COLLECTIONOPERATION_READ, datadogV2.COLLECTIONOPERATION_WRITE}) {
							return fmt.Errorf("create operation_list = %v", create.OperationList)
						}
						if create.PlainSet == nil || len(*create.PlainSet) != 2 {
							return fmt.Errorf("create plain_set = %v", create.PlainSet)
						}
						return nil
					}),
				),
			},
			{
				// Changing terraform_data's input makes its output, and so the
				// widget's collections, unknown again: an in-place update with
				// unknown collections. The defaulted operation_set stays known.
				Config: collectionAcceptanceConfig("[2]", fmt.Sprintf("[%q, %q]", u1, u2), fmt.Sprintf("[%q, %q]", t1, t2), "read"),
				ConfigPlanChecks: tfresource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(res, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(res, tfjsonpath.New("priority_list")),
						plancheck.ExpectUnknownValue(res, tfjsonpath.New("set_uuid")),
						plancheck.ExpectKnownValue(res, tfjsonpath.New("operation_set"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("read")})),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(res, "priority_list.#", "1"),
					tfresource.TestCheckResourceAttr(res, "priority_list.0", "2"),
					tfresource.TestCheckResourceAttr(res, "set_uuid.#", "2"),
					tfresource.TestCheckResourceAttr(res, "list_time.1", t2),
					tfresource.TestCheckResourceAttr(res, "operation_list.1", "read"),
					tfresource.TestCheckTypeSetElemAttr(res, "operation_set.*", "read"),
					tfresource.TestCheckNoResourceAttr(res, "window_map.%"),
					apiState(func(_ string, _, update, _ datadogV2.CollectionWidgetAttributes) error {
						if update.PriorityList == nil || !reflect.DeepEqual(*update.PriorityList, []datadogV2.CollectionPriority{datadogV2.COLLECTIONPRIORITY_MEDIUM}) {
							return fmt.Errorf("update priority_list = %v", update.PriorityList)
						}
						if update.SetUuid == nil || len(*update.SetUuid) != 2 {
							return fmt.Errorf("update set_uuid = %v", update.SetUuid)
						}
						return nil
					}),
				),
			},
			{
				ResourceName:      res,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
`
