package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/redSun64/LakeRelay/internal/model"
)

func TestEndpointPublishedVersionFollowsCurrentReleaseSnapshot(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ads.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ws, err := st.CreateWorkspace(ctx, model.Workspace{Name: "EHS", Description: "ehs"})
	if err != nil {
		t.Fatal(err)
	}

	ep1, err := st.CreateEndpoint(ctx, model.Endpoint{
		WorkspaceID: ws.ID,
		Slug:        "ehs-ep1",
		Name:        "EHS Endpoint 1",
		AuthMode:    "token",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ep1.PublishedVersion != "未发布" {
		t.Fatalf("expected ep1 unpublished before release, got %q", ep1.PublishedVersion)
	}

	rel1, err := st.CreateRelease(ctx, ReleaseInput{
		WorkspaceID: ws.ID,
		Summary:     "first release",
		Author:      "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	if rel1.Version != "v1.1.0" || rel1.EndpointCount != 1 {
		t.Fatalf("unexpected rel1: %+v", rel1)
	}

	ep2, err := st.CreateEndpoint(ctx, model.Endpoint{
		WorkspaceID: ws.ID,
		Slug:        "ehs-ep2",
		Name:        "EHS Endpoint 2",
		AuthMode:    "token",
	})
	if err != nil {
		t.Fatal(err)
	}

	list, err := st.ListEndpoints(ctx, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 endpoints, got %d", len(list))
	}
	gotByID := map[string]model.Endpoint{}
	for _, ep := range list {
		gotByID[ep.ID] = ep
	}
	if gotByID[ep1.ID].PublishedVersion != "v1.1.0" {
		t.Fatalf("expected ep1 publishedVersion=v1.1.0, got %q", gotByID[ep1.ID].PublishedVersion)
	}
	if gotByID[ep2.ID].PublishedVersion != "未发布" {
		t.Fatalf("expected ep2 publishedVersion=未发布, got %q", gotByID[ep2.ID].PublishedVersion)
	}

	gotEp2, err := st.GetEndpoint(ctx, ws.ID, ep2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotEp2.PublishedVersion != "未发布" {
		t.Fatalf("GetEndpoint(ep2) publishedVersion=%q, want 未发布", gotEp2.PublishedVersion)
	}

	gotEp2BySlug, err := st.GetEndpointBySlug(ctx, ws.ID, ep2.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if gotEp2BySlug.PublishedVersion != "未发布" {
		t.Fatalf("GetEndpointBySlug(ep2) publishedVersion=%q, want 未发布", gotEp2BySlug.PublishedVersion)
	}

	rel2, err := st.CreateRelease(ctx, ReleaseInput{
		WorkspaceID: ws.ID,
		Summary:     "second release",
		Author:      "tester",
	})
	if err != nil {
		t.Fatal(err)
	}
	if rel2.Version != "v1.2.0" || rel2.EndpointCount != 2 {
		t.Fatalf("unexpected rel2: %+v", rel2)
	}

	listAfterRel2, err := st.ListEndpoints(ctx, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, ep := range listAfterRel2 {
		if ep.PublishedVersion != "v1.2.0" {
			t.Fatalf("after rel2 expected %s publishedVersion=v1.2.0, got %q", ep.ID, ep.PublishedVersion)
		}
	}

	if _, err := st.RollbackRelease(ctx, ws.ID, rel1.ID); err != nil {
		t.Fatal(err)
	}

	listAfterRollback, err := st.ListEndpoints(ctx, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	gotRollback := map[string]model.Endpoint{}
	for _, ep := range listAfterRollback {
		gotRollback[ep.ID] = ep
	}
	if gotRollback[ep1.ID].PublishedVersion != "v1.1.0" {
		t.Fatalf("after rollback expected ep1 publishedVersion=v1.1.0, got %q", gotRollback[ep1.ID].PublishedVersion)
	}
	if gotRollback[ep2.ID].PublishedVersion != "未发布" {
		t.Fatalf("after rollback expected ep2 publishedVersion=未发布, got %q", gotRollback[ep2.ID].PublishedVersion)
	}
}
