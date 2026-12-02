// Command spectree prints dashboardmapping.SpecTree() as JSON, one record per
// HCL path. scripts/schema_diff.py compares two dumps.
package main

import (
	"encoding/json"
	"log"
	"os"

	dm "github.com/terraform-providers/terraform-provider-datadog/datadog/dashboardmapping"
)

func main() {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(dm.SpecTree()); err != nil {
		log.Fatal(err)
	}
}
