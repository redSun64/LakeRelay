package api

import (
	"github.com/redSun64/LakeRelay/internal/model"
	"testing"
)

func TestCrossDatabaseScope(t *testing.T) {
	c := model.Connection{WorkspaceID: "a", Database: "main", Family: model.FamilyMySQL, Host: "mysql", Port: 3306, Purpose: "direct", TenantPolicy: model.TenantPolicy{Enabled: true}}
	peer := c
	peer.Database = "other"
	if !canShareTenantPolicy(c, peer, "other") {
		t.Fatal("valid peer rejected")
	}
	for _, change := range []func(*model.Connection){
		func(x *model.Connection) { x.WorkspaceID = "b" },
		func(x *model.Connection) { x.Host = "remote" },
		func(x *model.Connection) { x.Port++ },
		func(x *model.Connection) { x.Family = model.FamilyPostgreSQL },
		func(x *model.Connection) { x.Purpose = "sync" },
		func(x *model.Connection) { x.Database = "third" },
		func(x *model.Connection) { x.TenantPolicy.Enabled = false },
	} {
		bad := peer
		change(&bad)
		if canShareTenantPolicy(c, bad, "other") {
			t.Fatal("invalid peer accepted")
		}
	}
}
