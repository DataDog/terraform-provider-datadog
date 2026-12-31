package fwprovider

import (
	"context"
	"log"
	"net/http"
	"sync"

	"github.com/DataDog/datadog-api-client-go/v2/api/datadogV2"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// permissionAliasCache maps every permission name, canonical or alias, to its permission ID.
// It is fetched at most once per provider. A 401/403 is cached too, so a credential without
// user_access_read costs one request per run; other failures are retried on the next call.
type permissionAliasCache struct {
	mu       sync.Mutex
	fetched  bool
	idByName map[string]string
}

func (c *permissionAliasCache) get(api *datadogV2.RolesApi, auth context.Context) map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fetched {
		return c.idByName
	}

	resp, httpResp, err := api.ListPermissions(auth, *datadogV2.NewListPermissionsOptionalParameters().WithIncludeScopes(true))
	if err != nil {
		if httpResp != nil && (httpResp.StatusCode == http.StatusUnauthorized || httpResp.StatusCode == http.StatusForbidden) {
			c.fetched = true
			log.Printf("[WARN] could not list permissions (status %d); the provider's credentials need the user_access_read permission to keep scope names as configured when a permission has more than one name. Storing scopes as returned by the API.", httpResp.StatusCode)
			return nil
		}
		log.Printf("[DEBUG] could not list permissions to resolve scope name aliases, storing scopes as returned by the API: %v", err)
		return nil
	}
	c.fetched = true

	idByName := map[string]string{}
	for _, perm := range resp.GetData() {
		attrs, ok := perm.GetAttributesOk()
		if !ok || attrs == nil {
			continue
		}
		id := perm.GetId()
		if name := attrs.GetName(); name != "" {
			idByName[name] = id
		}
		for _, alias := range attrs.GetNameAliases() {
			idByName[alias] = id
		}
	}
	c.idByName = idByName
	return idByName
}

// scopeNameResolver keeps the user's spelling of a scope when the API returns another name
// (usually the canonical one after a rename) for the same permission.
type scopeNameResolver struct {
	cache *permissionAliasCache
	api   *datadogV2.RolesApi
	auth  context.Context
}

func newScopeNameResolver(p *FrameworkProvider) scopeNameResolver {
	return scopeNameResolver{
		cache: p.permissionAliases,
		api:   p.DatadogApiInstances.GetRolesApiV2(),
		auth:  p.Auth,
	}
}

// resolve returns the scopes to store in state given the prior (plan or state) value and the
// scopes returned by the API. The permission list is only fetched when the two differ.
func (r scopeNameResolver) resolve(prior types.Set, returned []string) []string {
	if r.cache == nil || prior.IsNull() || prior.IsUnknown() {
		return returned
	}
	priorNames := getScopesFromStateAttribute(prior)
	if len(priorNames) == 0 || sameStringSet(priorNames, returned) {
		return returned
	}
	idByName := r.cache.get(r.api, r.auth)
	if idByName == nil {
		return returned
	}
	return preferPriorScopeNames(priorNames, returned, idByName)
}

// preferPriorScopeNames replaces each returned scope with the prior names that refer to the same
// permission. Returned scopes with no prior counterpart, or unknown to idByName, are kept as is.
func preferPriorScopeNames(prior, returned []string, idByName map[string]string) []string {
	priorByID := map[string][]string{}
	for _, name := range prior {
		if id, ok := idByName[name]; ok {
			priorByID[id] = append(priorByID[id], name)
		}
	}

	out := make([]string, 0, len(returned))
	seen := map[string]bool{}
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, name := range returned {
		id, ok := idByName[name]
		if !ok || len(priorByID[id]) == 0 {
			add(name)
			continue
		}
		for _, p := range priorByID[id] {
			add(p)
		}
	}
	return out
}

func sameStringSet(a, b []string) bool {
	set := make(map[string]bool, len(a))
	for _, s := range a {
		set[s] = true
	}
	other := make(map[string]bool, len(b))
	for _, s := range b {
		if !set[s] {
			return false
		}
		other[s] = true
	}
	return len(set) == len(other)
}
