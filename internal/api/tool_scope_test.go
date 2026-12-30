package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDatabaseReferencesRejectsReadOnlyKey(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/tools/database-references", nil)
	p := principal{KeyID: "reader", Scopes: []string{"read"}}
	r = r.WithContext(context.WithValue(r.Context(), principalCtxKey{}, p))
	w := httptest.NewRecorder()
	new(Server).handleDatabaseReferences(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected rejection before parsing, got %d", w.Code)
	}
}
