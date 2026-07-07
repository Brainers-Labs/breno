package permissions

import (
	"fmt"
)

type PermissionScope string

const (
	ScopeMemoryRead      PermissionScope = "memory.read"
	ScopeMemoryWrite     PermissionScope = "memory.write"
	ScopeGraphRead       PermissionScope = "graph.read"
	ScopeGraphWrite      PermissionScope = "graph.write"
	ScopeEventsPublish   PermissionScope = "events.publish"
	ScopeEventsSubscribe PermissionScope = "events.subscribe"
)

func CheckPermission(pluginPerms []string, required PermissionScope) error {
	for _, p := range pluginPerms {
		if p == string(required) {
			return nil
		}
	}
	return fmt.Errorf("plugin does not possess required permission scope: %s", required)
}
