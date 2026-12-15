package desktop

import (
	"encoding/json"
	"fmt"
	"github.com/IMSVAI/libredive/internal/paddock"
)

// Older ACP agents advertise availableModes instead of configOptions.
func options(raw, modes json.RawMessage) any {
	var opts []object
	if json.Unmarshal(raw, &opts) == nil && len(opts) > 0 {
		return opts
	}
	var m struct {
		CurrentModeID  string
		AvailableModes []struct{ ID, Name, Description string }
	}
	if json.Unmarshal(modes, &m) != nil || len(m.AvailableModes) == 0 {
		return []object{}
	}
	var values []object
	for _, item := range m.AvailableModes {
		values = append(values, object{"value": item.ID, "name": item.Name, "description": item.Description})
	}
	return []object{{"id": "mode", "category": "mode", "name": "Mode", "type": "select", "currentValue": m.CurrentModeID, "options": values}}
}

// Requests can appear in replay long after the user has answered them.
func pending(s paddock.Snapshot, id any) bool {
	var v any
	if raw, ok := id.(json.RawMessage); ok {
		if json.Unmarshal(raw, &v) != nil {
			return false
		}
	} else {
		v = id
	}
	for _, raw := range s.PendingRequests {
		var req struct{ ID string }
		if json.Unmarshal(raw, &req) == nil && req.ID == fmt.Sprint(v) {
			return true
		}
	}
	return false
}
