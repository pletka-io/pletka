// Package adoptionsource names the source release an adoption receipt was
// taken from when its writer gave none. Every writer of weave_adoptions (the
// adoption store and project restore) uses it, so they cannot disagree.
package adoptionsource

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/pletka-io/pletka/pkg/database/sqlcgen"
	"github.com/pletka-io/pletka/pkg/domain"
)

// Version returns the release the consumer's chain pins the source at when
// that release holds the entity, else the newest live release that does. A
// source reached through a pinned parent is pinned at the release that
// parent's pinned release took it at. A consumer that follows a direct
// parent's draft on purpose, or an entity no release holds, gets an empty
// version; a release cut refuses while one remains.
func Version(ctx context.Context, q *sqlcgen.Queries, projectID, sourceProjectID, entityType, entityID string) (string, error) {
	pin, err := q.WeaveAdoptionSourcePin(ctx, sqlcgen.WeaveAdoptionSourcePinParams{ProjectID: projectID, ParentProjectID: sourceProjectID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return "", fmt.Errorf("read parent link for adoption: %w", err)
	case pin.SourceMode == string(domain.DependencySourceDraft) && pin.Depth == 1:
		return "", nil
	case pin.SourceMode == string(domain.DependencySourceDraft):
		// An ancestor reached through draft links pins nothing; fall back
		// to the newest release that holds the entity, as before.
	case pin.SourceVersion != "":
		ok, err := q.WeaveReleaseContainsEntity(ctx, sqlcgen.WeaveReleaseContainsEntityParams{SourceProjectID: sourceProjectID, Version: pin.SourceVersion, EntityType: entityType, EntityID: entityID})
		if err != nil {
			return "", fmt.Errorf("check pinned release for adoption: %w", err)
		}
		if ok {
			return pin.SourceVersion, nil
		}
	}
	version, err := q.WeaveLatestReleaseContaining(ctx, sqlcgen.WeaveLatestReleaseContainingParams{SourceProjectID: sourceProjectID, EntityType: entityType, EntityID: entityID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find release holding adopted entity: %w", err)
	}
	return version, nil
}

// PinnedRelease returns the release the consumer's chain pins the source at,
// or "" when the consumer reaches the source through a draft link or not at
// all. The adopt panel offers, and the adopt endpoint accepts, only this
// release for such a source: to take newer content the consumer re-pins.
func PinnedRelease(ctx context.Context, q *sqlcgen.Queries, projectID, sourceProjectID string) (string, error) {
	pin, err := q.WeaveAdoptionSourcePin(ctx, sqlcgen.WeaveAdoptionSourcePinParams{ProjectID: projectID, ParentProjectID: sourceProjectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read parent link for adoption: %w", err)
	}
	if pin.SourceMode == string(domain.DependencySourceDraft) {
		return "", nil
	}
	return pin.SourceVersion, nil
}
