package test

import (
	"regexp"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
)

// rumApplicationMinAge is how old an application must be before the sweeper deletes it.
// Younger ones may belong to a live run in progress.
const rumApplicationMinAge = time.Hour

// providerTestRumApplicationName matches the names uniqueEntityName generates,
// "tf-<TestName>-<buildID>-<unix ts>", plus the short suffix some tests append
// ("-updated", "-extra"). Applications that do not match are left alone.
var providerTestRumApplicationName = regexp.MustCompile(`^tf-.+-(local|\d+)-\d{10}(-[a-z]+)?$`)

// TestSweepRumApplications deletes RUM applications left behind by live runs that
// stopped before destroying them. The org caps RUM applications, so leaked ones
// eventually make every test that creates an application fail with
// "Reached the maximum amount of RUM applications".
func TestSweepRumApplications(t *testing.T) {
	skipUnlessSweepRequested(t)

	ctx, client := newSweepAPIClient(t)
	if client == nil {
		return
	}
	api := datadogV2.NewRUMApi(client)

	resp, _, err := api.GetRUMApplications(ctx)
	if err != nil {
		t.Logf("RUM application sweep: failed to list applications: %v", err)
		return
	}

	apps := resp.GetData()
	cutoff := time.Now().Add(-rumApplicationMinAge)
	var deleted int
	for _, app := range apps {
		attrs := app.GetAttributes()
		name := attrs.GetName()
		if !isStaleTestRumApplication(name, attrs.GetCreatedAt(), cutoff) {
			continue
		}
		id := attrs.GetApplicationId()
		if id == uuid.Nil {
			t.Logf("RUM application sweep: skipping %q, no application ID", name)
			continue
		}
		if _, err := api.DeleteRUMApplication(ctx, id); err != nil {
			t.Logf("RUM application sweep: failed to delete %q (id=%s): %v", name, id, err)
			continue
		}
		deleted++
	}

	t.Logf("RUM application sweep: found %d applications, deleted %d stale test applications", len(apps), deleted)
}

func isStaleTestRumApplication(name string, createdAtMillis int64, cutoff time.Time) bool {
	return providerTestRumApplicationName.MatchString(name) && time.UnixMilli(createdAtMillis).Before(cutoff)
}

func TestIsStaleTestRumApplication(t *testing.T) {
	now := time.Now()
	cutoff := now.Add(-rumApplicationMinAge)
	old := now.Add(-2 * time.Hour).UnixMilli()
	recent := now.Add(-10 * time.Minute).UnixMilli()

	for _, tc := range []struct {
		name      string
		createdAt int64
		want      bool
	}{
		{"tf-TestAccRumRetentionFilterCrossProductSampling-local-1796982003", old, true},
		{"tf-TestAccDatadogRUMApplication_Basic-2847193-1796982003", old, true},
		{"tf-TestAccDatadogRUMApplication_Basic-local-1796982003-updated", old, true},
		{"tf-TestAccDatadogRUMApplicationDatasourceErrorMultiple-local-1796982003-extra", old, true},
		// A matching application from a run that may still be in progress.
		{"tf-TestAccDatadogRUMApplication_Basic-local-1796982003", recent, false},
		// Names seen on real applications in the test org, or that only look like test names.
		{"S8-integration-tests", old, false},
		{"Synthetic Tests Default Application", old, false},
		{"updated_name_for_my_existing_rum_application", old, false},
		{"%s2", old, false},
		{"tf-prod-frontend", old, false},
		{"my-tf-app-local-1796982003", old, false},
	} {
		if got := isStaleTestRumApplication(tc.name, tc.createdAt, cutoff); got != tc.want {
			t.Errorf("isStaleTestRumApplication(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
