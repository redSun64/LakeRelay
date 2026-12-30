package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

func TestSaveProfileMultiKindsAndSecretRef(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "ads.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	base := model.Connection{
		WorkspaceID: "default",
		ProfileName: "pg-cluster",
		Kind:        "postgres",
		Host:        "127.0.0.1",
		Port:        5432,
		Username:    "readonly",
		SecretRef:   "env:PG_RO_PASS",
		SSLMode:     "prefer",
	}
	m1 := model.Connection{
		WorkspaceID: "default",
		Name:        "pg-cluster / app_a",
		Kind:        "postgres",
		Purpose:     "direct",
		Host:        "127.0.0.1",
		Port:        5432,
		Database:    "app_a",
		Schema:      "public",
		Username:    "readonly",
		SSLMode:     "prefer",
		Revision:    1,
		Status:      "connected",
	}
	m2 := m1
	m2.Name = "pg-cluster / app_b"
	m2.Database = "app_b"
	m2.Schema = "analytics"

	if err := st.SaveProfile(ctx, base, []model.Connection{m1, m2}); err != nil {
		t.Fatal(err)
	}

	conns, err := st.ListConnections(ctx, "default")
	if err != nil || len(conns) != 2 {
		t.Fatalf("expected 2 connections, got %d (%v)", len(conns), err)
	}
	if conns[0].ProfileID == "" || conns[0].ProfileID != conns[1].ProfileID {
		t.Fatalf("expected shared profileId, got %q and %q", conns[0].ProfileID, conns[1].ProfileID)
	}
	if conns[0].SecretRef != "env:PG_RO_PASS" || conns[1].SecretRef != "env:PG_RO_PASS" {
		t.Fatalf("expected shared secretRef, got %q and %q", conns[0].SecretRef, conns[1].SecretRef)
	}
	if conns[0].TenantPolicy.Enabled || conns[1].TenantPolicy.Enabled {
		t.Fatalf("expected PG profile members to keep tenant policy disabled by default")
	}

	// Changing profile kind on update must fail with conflict.
	badBase := base
	badBase.ProfileID = conns[0].ProfileID
	badBase.Kind = "mysql"
	if err := st.SaveProfile(ctx, badBase, conns); err == nil {
		t.Fatal("expected error when changing profile kind")
	}
}
