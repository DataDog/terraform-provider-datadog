package fwprovider

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"gopkg.in/yaml.v3"

	"github.com/terraform-providers/terraform-provider-datadog/datadog/internal/utils"
)

const (
	catalogPatchModeOrgConfig = "idp_catalog_sync_patch_mode_enabled"
)

// catalogPatchNotApplicableMessages are the 400 errors of the server that a POST can fix:
// the stored entity is not v3, or it is stored with another apiVersion than the declared one.
var catalogPatchNotApplicableMessages = []string{
	"does not support partial updates",
	"apiVersion does not match the stored entity",
}

var errCatalogPatchNotApplicable = errors.New("catalog entity cannot be patched")

// replacesWholeEntityObject mirrors the server: these objects are replaced as a whole by a PATCH
// instead of being merged key by key.
func replacesWholeEntityObject(path []string) bool {
	if len(path) == 2 && path[0] == "extensions" {
		return true
	}
	return slices.Equal(path, []string{"spec", "interface", "definition"})
}

func parseEntityMap(entityYAML string) (map[string]any, error) {
	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(entityYAML), &parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

// buildEntityPatchBody returns the PATCH document that turns the previous declared entity into the next one.
// A key declared before and not anymore becomes null, which removes it on the server.
func buildEntityPatchBody(previousYAML, nextYAML string) (map[string]any, error) {
	next, err := parseEntityMap(nextYAML)
	if err != nil {
		return nil, fmt.Errorf("parsing planned entity: %w", err)
	}
	previous, err := parseEntityMap(previousYAML)
	if err != nil {
		return nil, fmt.Errorf("parsing previous entity: %w", err)
	}

	body := diffEntityMaps(previous, next, nil)
	if body == nil {
		body = make(map[string]any)
	}
	addEntityIdentity(body, next)
	return body, nil
}

func diffEntityMaps(previous, next map[string]any, path []string) map[string]any {
	var patch map[string]any
	set := func(key string, value any) {
		if patch == nil {
			patch = make(map[string]any)
		}
		patch[key] = value
	}

	for key, nextValue := range next {
		previousValue, existed := previous[key]
		if !existed {
			set(key, nextValue)
			continue
		}
		keyPath := append(slices.Clone(path), key)
		previousMap, previousIsMap := previousValue.(map[string]any)
		nextMap, nextIsMap := nextValue.(map[string]any)
		if previousIsMap && nextIsMap && !replacesWholeEntityObject(keyPath) {
			if nested := diffEntityMaps(previousMap, nextMap, keyPath); nested != nil {
				set(key, nested)
			}
			continue
		}
		if !reflect.DeepEqual(previousValue, nextValue) {
			set(key, nextValue)
		}
	}
	for key := range previous {
		if _, stillDeclared := next[key]; !stillDeclared {
			set(key, nil)
		}
	}
	return patch
}

// addEntityIdentity adds the fields that the server needs to find the entity, even when they did not change.
func addEntityIdentity(body, next map[string]any) {
	for _, key := range []string{"apiVersion", "kind"} {
		if value, ok := next[key]; ok {
			body[key] = value
		}
	}
	nextMetadata, _ := next["metadata"].(map[string]any)
	if nextMetadata == nil {
		return
	}
	bodyMetadata, _ := body["metadata"].(map[string]any)
	if bodyMetadata == nil {
		bodyMetadata = make(map[string]any)
		body["metadata"] = bodyMetadata
	}
	for _, key := range []string{"name", "namespace"} {
		if value, ok := nextMetadata[key]; ok {
			bodyMetadata[key] = value
		}
	}
}

// projectOntoDeclaredEntity keeps, from the remote entity, only the keys that the declared entity has.
// Fields that were set outside Terraform, such as in the UI, are left out so they do not show as drift.
func projectOntoDeclaredEntity(remote, declared map[string]any, path []string) map[string]any {
	projected := make(map[string]any, len(declared))
	for key, declaredValue := range declared {
		remoteValue, ok := remote[key]
		if !ok {
			continue
		}
		keyPath := append(slices.Clone(path), key)
		declaredMap, declaredIsMap := declaredValue.(map[string]any)
		remoteMap, remoteIsMap := remoteValue.(map[string]any)
		if declaredIsMap && remoteIsMap && !replacesWholeEntityObject(keyPath) {
			projected[key] = projectOntoDeclaredEntity(remoteMap, declaredMap, keyPath)
			continue
		}
		projected[key] = remoteValue
	}
	return projected
}

// projectEntityYAML returns the remote entity restricted to the keys of the previously declared one.
// With no previous entity, such as after an import, the remote entity is returned unchanged.
func projectEntityYAML(remoteYAML, declaredYAML string) (string, error) {
	if strings.TrimSpace(declaredYAML) == "" {
		return remoteYAML, nil
	}
	declared, err := parseEntityMap(declaredYAML)
	if err != nil || declared == nil {
		return remoteYAML, nil
	}
	remote, err := parseEntityMap(remoteYAML)
	if err != nil {
		return "", fmt.Errorf("parsing remote entity: %w", err)
	}
	projected, err := yaml.Marshal(projectOntoDeclaredEntity(remote, declared, nil))
	if err != nil {
		return "", fmt.Errorf("marshalling projected entity: %w", err)
	}
	return string(projected), nil
}

// patchModeFromOrgConfig decides between PATCH and POST for an update. PATCH is the default:
// only an org that explicitly turned the setting off gets POST. When the setting cannot be read,
// PATCH is safe because it never removes fields that Terraform does not declare.
func patchModeFromOrgConfig(response datadogV2.OrgConfigGetResponse, err error) (bool, string) {
	if err != nil {
		return true, fmt.Sprintf("cannot read org config %s, using PATCH: %v", catalogPatchModeOrgConfig, err)
	}
	enabled, isBool := response.Data.Attributes.Value.(bool)
	if !isBool {
		return true, fmt.Sprintf("org config %s is not a boolean, using PATCH", catalogPatchModeOrgConfig)
	}
	return enabled, ""
}

// isPatchNotApplicable reports whether a failed PATCH should be retried as a POST: the entity does not
// exist yet, or the server cannot patch it. Other 400 responses are validation errors and are returned.
func isPatchNotApplicable(resp *http.Response, err error) bool {
	if resp == nil {
		return false
	}
	if resp.StatusCode == http.StatusNotFound {
		return true
	}
	if resp.StatusCode != http.StatusBadRequest {
		return false
	}
	var apiErr utils.CustomRequestAPIError
	if !errors.As(err, &apiErr) {
		return false
	}
	body := string(apiErr.Body())
	return slices.ContainsFunc(catalogPatchNotApplicableMessages, func(message string) bool {
		return strings.Contains(body, message)
	})
}
