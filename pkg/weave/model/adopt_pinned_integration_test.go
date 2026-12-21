//go:build integration

package model_test

import (
	"context"
	"errors"
	"testing"

	"github.com/pletka-io/pletka/internal/testdb"
	"github.com/pletka-io/pletka/pkg/weave/model"
)

// TestAdoptSource_PinnedParentAdoptsFromThePinnedReleaseOnly pins that the
// detail view's Adopt button obeys the parent link: a project pinned to a
// release records that release on the receipt, and refuses a model that
// exists only in the source's draft.
func TestAdoptSource_PinnedParentAdoptsFromThePinnedReleaseOnly(t *testing.T) {
	pool := testdb.Pool(t)
	ctx := context.Background()

	const (
		src       = "ZAPVS"
		dst       = "ZAPVD"
		owner     = "ZAPVS_OWNER"
		released  = "ZAPVSM.1"
		draftOnly = "ZAPVSM.2"
		version   = "1.0.0"
	)
	t.Cleanup(func() {
		bg := context.Background()
		mustCleanup(pool, bg, `DELETE FROM weave_adoptions WHERE project_id = $1`, dst)
		mustCleanup(pool, bg, `DELETE FROM weave_project_inheritance WHERE project_id = $1`, dst)
		mustCleanup(pool, bg, `DELETE FROM weave_models_archive WHERE project_id = $1`, src)
		mustCleanup(pool, bg, `DELETE FROM weave_models WHERE project_id = $1`, src)
		mustCleanup(pool, bg, `DELETE FROM weave_releases WHERE project_id = $1`, src)
		mustCleanup(pool, bg, `DELETE FROM weave_projects WHERE id IN ($1, $2)`, src, dst)
		mustCleanup(pool, bg, `DELETE FROM weave_actors WHERE id = $1`, owner)
	})
	mustFork(t, pool, ctx, `INSERT INTO weave_actors (id, display_name, slug) VALUES ($1, $1, $1)`, owner)
	mustFork(t, pool, ctx, `INSERT INTO weave_projects (id, owner_id) VALUES ($1, $3), ($2, $3)`, src, dst, owner)
	mustFork(t, pool, ctx, `INSERT INTO weave_releases (project_id, version, created_by_id) VALUES ($1, $2, $3)`, src, version, owner)
	mustFork(t, pool, ctx, `INSERT INTO weave_models (id, project_id, system_name, ui_name, status)
		VALUES ($2, $1, 'released', '{"en":"Released"}', 'draft'),
		       ($3, $1, 'draftonly', '{"en":"Draft only"}', 'draft')`, src, released, draftOnly)
	mustFork(t, pool, ctx, `INSERT INTO weave_models_archive (id, project_id, system_name, ui_name, status, version_number)
		VALUES ($2, $1, 'released', '{"en":"Released"}', 'published', $3)`, src, released, version)
	mustFork(t, pool, ctx, `INSERT INTO weave_project_inheritance (project_id, parent_project_id, is_primary, source_mode, source_version)
		VALUES ($1, $2, true, 'release', $3)`, dst, src, version)

	svc := newForkTestService(pool)
	actx := forkTestContext(t)

	if err := svc.AdoptSource(actx, dst, released); err != nil {
		t.Fatalf("AdoptSource of a model in the pinned release: %v", err)
	}
	var got string
	if err := pool.QueryRow(ctx, `SELECT source_version FROM weave_adoptions
		WHERE project_id = $1 AND source_entity_id = $2`, dst, released).Scan(&got); err != nil {
		t.Fatalf("read receipt: %v", err)
	}
	if got != version {
		t.Errorf("receipt source_version = %q, want the pinned release %q", got, version)
	}

	err := svc.AdoptSource(actx, dst, draftOnly)
	var verr *model.ErrValidation
	if !errors.As(err, &verr) {
		t.Fatalf("AdoptSource of a draft-only model under a pin = %v, want a validation refusal", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM weave_adoptions
		WHERE project_id = $1 AND source_entity_id = $2`, dst, draftOnly).Scan(&n); err != nil {
		t.Fatalf("count receipts: %v", err)
	}
	if n != 0 {
		t.Errorf("a refused adoption wrote %d receipt(s)", n)
	}
}
