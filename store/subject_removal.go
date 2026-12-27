// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"context"
	"fmt"
)

// deleteBySubject deletes the rows of table whose subject_id equals
// subjectId and returns their number. One statement on the visible column
// neither reads payloads nor depends on the handles, which a host may change
// while it migrates them. table is a constant of the calling store.
func (b *baseStore) deleteBySubject(ctx context.Context, table, subjectId string) (int, error) {
	return b.deleteCounted(ctx, table, "subject_id = $1", subjectId)
}

// deleteBySubjectAndClient is deleteBySubject limited to one client.
func (b *baseStore) deleteBySubjectAndClient(ctx context.Context, table, subjectId, clientId string) (int, error) {
	return b.deleteCounted(ctx, table, "subject_id = $1 AND client_id = $2", subjectId, clientId)
}

func (b *baseStore) deleteCounted(ctx context.Context, table, where string, args ...any) (int, error) {
	tag, err := b.pool.Exec(ctx, "DELETE FROM "+table+" WHERE "+where, args...)
	if err != nil {
		return 0, fmt.Errorf("delete from %s by subject: %w", table, err)
	}
	n := int(tag.RowsAffected())
	b.logger.Debug("records removed by subject", "table", table, "count", n)
	return n, nil
}
