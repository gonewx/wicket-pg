// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package e2e_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/gonewx/wicket-pg/migrations"
	"github.com/gonewx/wicket-pg/store"
	"github.com/gonewx/wicket/storage"
	"github.com/gonewx/wicket/storage/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestE2EConcurrencyContractUnderStricterIsolation asserts that a database
// whose default isolation is above READ COMMITTED still gives the port's
// outcomes: one winner, and the documented sentinel for everyone else.
func TestE2EConcurrencyContractUnderStricterIsolation(t *testing.T) {
	base := newScratchPool(t)
	if err := migrations.Up(t.Context(), base); err != nil {
		t.Fatalf("Up: %v", err)
	}
	for _, level := range []string{"repeatable read", "serializable"} {
		t.Run(level, func(t *testing.T) {
			ctx := t.Context()
			cfg := base.Config()
			cfg.MaxConns = 16
			cfg.ConnConfig.RuntimeParams["default_transaction_isolation"] = level
			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			if err != nil {
				t.Fatalf("pool: %v", err)
			}
			defer pool.Close()
			codes := store.NewAuthorizationCodeStore(pool, discardLogger())
			refresh := store.NewRefreshTokenStore(pool, discardLogger())

			race := func(loser error, call func() error) {
				t.Helper()
				errs := make([]error, 16)
				start := make(chan struct{})
				var wg sync.WaitGroup
				for i := range errs {
					wg.Go(func() { <-start; errs[i] = call() })
				}
				close(start)
				wg.Wait()
				won := 0
				for _, err := range errs {
					if err == nil {
						won++
					} else if !errors.Is(err, loser) {
						t.Errorf("loser got %v, want %v", err, loser)
					}
				}
				if won != 1 {
					t.Errorf("%d winners, want 1", won)
				}
			}
			for round := range 10 {
				h := fmt.Sprintf("%s-%d", level, round)
				if err := codes.StoreAuthorizationCode(ctx, h, &models.AuthorizationCode{}); err != nil {
					t.Fatalf("store code: %v", err)
				}
				race(storage.ErrNotFound, func() error { _, err := codes.TakeAuthorizationCode(ctx, h); return err })
				if err := refresh.StoreRefreshToken(ctx, h, &models.RefreshToken{SessionId: h}); err != nil {
					t.Fatalf("store token: %v", err)
				}
				race(storage.ErrVersionConflict, func() error {
					return refresh.UpdateRefreshToken(ctx, h, &models.RefreshToken{SessionId: h}, 1)
				})
			}
		})
	}
}
