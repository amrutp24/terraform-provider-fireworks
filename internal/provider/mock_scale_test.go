package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
)

func (m *mockFireworks) serveScale(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPatch {
		// The real API answers 501 for other verbs on this route.
		http.Error(w, `{"code":12,"message":"Method Not Allowed"}`, http.StatusNotImplemented)
		return
	}
	if _, ok := m.deployments[id]; !ok {
		http.Error(w, fmt.Sprintf(`{"code":5,"message":"Deployment accounts/test-account/deployments/%s not found"}`, id), http.StatusNotFound)
		return
	}
	var body struct {
		ReplicaCount *int64 `json:"replicaCount"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.ReplicaCount == nil {
		http.Error(w, `{"code":3,"message":"replicaCount is required"}`, http.StatusBadRequest)
		return
	}
	if m.scaled == nil {
		m.scaled = map[string]int64{}
	}
	m.scaled[id] = *body.ReplicaCount
	writeJSON(w, map[string]string{})
}
