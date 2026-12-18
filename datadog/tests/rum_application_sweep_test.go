package test

import (
	"regexp"
	"testing"
	"time"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/google/uuid"
)

// rumApplicationMinAge is how old an application must be before the sweeper deletes it.
// Runs from different branches share the test org and `make testacc` allows 180m, so a
// younger application may still be in use by an overlapping run.
const rumApplicationMinAge = 3 * time.Hour

// providerTestRumApplicationName matches the names uniqueEntityName generates for
// acceptance tests, "tf-TestAcc<...>-<buildID>-<unix ts>", plus the suffixes the RUM
// application tests append. Requiring the TestAcc prefix keeps a real application
// that happens to follow the tf-<x>-<n>-<ts> shape out of reach, without a list of
// test names that goes stale when a test is added.
var providerTestRumApplicationName = regexp.MustCompile(`^tf-TestAcc.+-(local|\d+)-\d{10}(-updated|-extra)?$`)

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
	if !isTestOrg() {
		// Skip rather than fail: the sweep step gates the acceptance tests in CI, and a
		// transient error on the org lookup also reads as "not the test org".
		// testAccPreCheck still fails the live tests if the keys really are wrong.
		t.Skip("RUM application sweep: could not verify that the keys belong to the test organization")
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
	old := cutoff.Add(-time.Hour).UnixMilli()
	recent := cutoff.Add(time.Hour).UnixMilli()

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
		{"tf-checkout-123-1796982003", old, false},
		{"tf-TestAccDatadogRUMApplication_Basic-local-1796982003-staging", old, false},
		// The fixed applications that retention filter and operation tests share. Deleting one
		// burns its ID for good.
		{rumSharedTestApplication.name, old, false},
		{rumRetentionFiltersOrderTestApplication.name, old, false},
	} {
		if got := isStaleTestRumApplication(tc.name, tc.createdAt, cutoff); got != tc.want {
			t.Errorf("isStaleTestRumApplication(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
