// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gonewx/wicket/storage"
	"github.com/gonewx/wicket/storage/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BackchannelAuthenticationRequestStore is the pgx-backed adapter for the
// wicket storage.BackchannelAuthenticationRequestStore port. Each record is
// one row keyed by the opaque auth_req_id (handle is the primary key) with
// the model serialized into the payload column. version is the optimistic
// concurrency column and the only source of the record's Version on read.
// expires_at is derived at
// write time from the model's ExpirationTime — a zero value is stored as
// NULL so the record never expires — and reclaimed only by an explicit
// RemoveBackchannelAuthenticationRequestsBySubject deletes every CIBA request whose subject
// (GrantSubjectId(), not the SubjectId field) equals subjectId, for every client, in one DELETE on the
// subject_id column and returns how many rows were removed. Zero matches
// return (0, nil). An empty subjectId returns (0, nil) without issuing SQL,
// so records without a subject are never selected.
func (s *BackchannelAuthenticationRequestStore) RemoveBackchannelAuthenticationRequestsBySubject(ctx context.Context, subjectId string) (_ int, err error) {
	defer s.logFailure("BackchannelAuthenticationRequestStore.RemoveBackchannelAuthenticationRequestsBySubject", &err)
	if subjectId == "" {
		return 0, nil
	}
	return s.deleteBySubject(ctx, "backchannel_auth_requests", subjectId)
}

// RemoveBackchannelAuthenticationRequestsBySubjectAndClient is RemoveBackchannelAuthenticationRequestsBySubject
// limited to the records whose client_id equals clientId. If either argument
// is empty, it returns (0, nil) without issuing SQL.
func (s *BackchannelAuthenticationRequestStore) RemoveBackchannelAuthenticationRequestsBySubjectAndClient(ctx context.Context, subjectId, clientId string) (_ int, err error) {
	defer s.logFailure("BackchannelAuthenticationRequestStore.RemoveBackchannelAuthenticationRequestsBySubjectAndClient", &err)
	if subjectId == "" || clientId == "" {
		return 0, nil
	}
	return s.deleteBySubjectAndClient(ctx, "backchannel_auth_requests", subjectId, clientId)
}

// RemoveExpired call.
type BackchannelAuthenticationRequestStore struct {
	baseStore
}

// NewBackchannelAuthenticationRequestStore assembles a CIBA request store
// on a host-owned pool. The pool is never created or closed here; a nil
// logger falls back to slog.Default() via newBase.
func NewBackchannelAuthenticationRequestStore(pool *pgxpool.Pool, logger *slog.Logger) *BackchannelAuthenticationRequestStore {
	return &BackchannelAuthenticationRequestStore{baseStore: newBase(pool, logger)}
}

// StoreBackchannelAuthenticationRequest writes a record under the
// caller-supplied request id. The write is insert-only: a request id that
// already exists fails with storage.ErrDuplicateHandle and the stored
// record is left unchanged. The stored record carries version 1, written
// back to the caller's data.Version on success. expires_at is derived from
// the model's
// ExpirationTime: a zero value is stored as NULL (never expires), a
// non-zero value is stored as-is; no clock inside the adapter is involved.
func (s *BackchannelAuthenticationRequestStore) StoreBackchannelAuthenticationRequest(ctx context.Context, requestID string, data *models.BackchannelAuthenticationRequest) (err error) {
	defer s.logFailure("BackchannelAuthenticationRequestStore.StoreBackchannelAuthenticationRequest", &err)
	if data == nil {
		return errNilRecord
	}
	enc := *data
	enc.Version = 1
	payload, err := s.codec.encode(&enc)
	if err != nil {
		return fmt.Errorf("store backchannel authentication request payload: %w", err)
	}
	_, err = s.pool.Exec(ctx,
		"INSERT INTO backchannel_auth_requests (handle, version, subject_id, client_id, expires_at, payload) VALUES ($1, 1, $2, $3, $4, $5)",
		requestID, nullIfEmpty(data.GrantSubjectId()), nullIfEmpty(data.ClientId), expiresAtPtr(data.ExpirationTime), payload)
	if err != nil {
		return mapDuplicateErr(err, storage.ErrDuplicateHandle)
	}
	data.Version = 1
	s.logger.Debug("backchannel authentication request stored", "handle_prefix", handlePrefix(requestID))
	return nil
}

// FindBackchannelAuthenticationRequest returns an independent copy of the
// record for the request id. A missing request id fails with
// storage.ErrNotFound and a nil record; the result is never (nil, nil).
func (s *BackchannelAuthenticationRequestStore) FindBackchannelAuthenticationRequest(ctx context.Context, requestID string) (_ *models.BackchannelAuthenticationRequest, err error) {
	defer s.logFailure("BackchannelAuthenticationRequestStore.FindBackchannelAuthenticationRequest", &err)
	if !storableText(requestID) {
		return nil, storage.ErrNotFound
	}
	var version int
	var payload []byte
	err = s.pool.QueryRow(ctx,
		"SELECT version, payload FROM backchannel_auth_requests WHERE handle = $1", requestID).Scan(&version, &payload)
	if err != nil {
		return nil, mapReadErr(err, storage.ErrNotFound)
	}
	data := new(models.BackchannelAuthenticationRequest)
	if err := s.codec.decode(payload, data); err != nil {
		return nil, fmt.Errorf("decode backchannel authentication request payload: %w", err)
	}
	// The version column is authoritative; rows written before migration
	// 000007 carry no Version in their payload.
	data.Version = version
	s.logger.Debug("backchannel authentication request read", "handle_prefix", handlePrefix(requestID), "found", true)
	return data, nil
}

// UpdateBackchannelAuthenticationRequest replaces the record under the
// request id only when the stored version equals expectedVersion, in one
// conditional UPDATE that also bumps the version column and refreshes the
// payload, the derived expires_at and the subject_id and client_id columns
// (a host may name or change the user when it approves). On success the new version
// expectedVersion+1 is written back to data.Version. Zero matched rows are
// told apart by a follow-up existence check: a missing request id fails
// with storage.ErrNotFound and creates nothing, a version mismatch fails
// with storage.ErrVersionConflict and leaves the record unchanged.
func (s *BackchannelAuthenticationRequestStore) UpdateBackchannelAuthenticationRequest(ctx context.Context, requestID string, data *models.BackchannelAuthenticationRequest, expectedVersion int) (err error) {
	defer s.logFailure("BackchannelAuthenticationRequestStore.UpdateBackchannelAuthenticationRequest", &err)
	if data == nil {
		return errNilRecord
	}
	enc := *data
	enc.Version = expectedVersion + 1
	payload, err := s.codec.encode(&enc)
	if err != nil {
		return fmt.Errorf("update backchannel authentication request payload: %w", err)
	}
	tag, err := s.pool.Exec(ctx,
		"UPDATE backchannel_auth_requests SET version = version + 1, payload = $2, expires_at = $3, subject_id = $5, client_id = $6 "+
			"WHERE handle = $1 AND version = $4",
		requestID, payload, expiresAtPtr(data.ExpirationTime), expectedVersion,
		nullIfEmpty(data.GrantSubjectId()), nullIfEmpty(data.ClientId))
	if err != nil {
		return fmt.Errorf("update backchannel authentication request: %w", err)
	}
	if tag.RowsAffected() == 1 {
		data.Version = expectedVersion + 1
		s.logger.Debug("backchannel authentication request updated", "handle_prefix", handlePrefix(requestID))
		return nil
	}
	var one int
	err = s.pool.QueryRow(ctx,
		"SELECT 1 FROM backchannel_auth_requests WHERE handle = $1", requestID).Scan(&one)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return storage.ErrNotFound
		}
		return fmt.Errorf("recheck backchannel authentication request existence: %w", err)
	}
	return storage.ErrVersionConflict
}

// RemoveBackchannelAuthenticationRequest deletes the record for the request
// id. Removing a request id that is not present is a successful no-op.
func (s *BackchannelAuthenticationRequestStore) RemoveBackchannelAuthenticationRequest(ctx context.Context, requestID string) (err error) {
	defer s.logFailure("BackchannelAuthenticationRequestStore.RemoveBackchannelAuthenticationRequest", &err)
	_, err = s.pool.Exec(ctx,
		"DELETE FROM backchannel_auth_requests WHERE handle = $1", requestID)
	if err != nil {
		return fmt.Errorf("remove backchannel authentication request: %w", err)
	}
	s.logger.Debug("backchannel authentication request removed", "handle_prefix", handlePrefix(requestID))
	return nil
}

// RemoveExpired deletes records whose ExpirationTime precedes cutoff,
// strictly (a record with expires_at == cutoff is kept), and returns how
// many were removed. Rows with a NULL expires_at (zero-value ExpirationTime,
// never expires) are never touched. It reclaims space only; expiry
// judgement remains on the core side, so no clock function appears in the
// SQL.
func (s *BackchannelAuthenticationRequestStore) RemoveExpired(ctx context.Context, cutoff time.Time) (_ int, err error) {
	defer s.logFailure("BackchannelAuthenticationRequestStore.RemoveExpired", &err)
	tag, err := s.pool.Exec(ctx,
		"DELETE FROM backchannel_auth_requests WHERE expires_at IS NOT NULL AND expires_at < $1", cutoff)
	if err != nil {
		return 0, fmt.Errorf("remove expired backchannel authentication requests: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// ConformsTo reports the suite version this adapter is verified against.
func (s *BackchannelAuthenticationRequestStore) ConformsTo() string {
	return verifiedSuiteVersion
}

// expiresAtPtr converts the ExpirationTime-family value for storage: a zero
// value becomes nil (SQL NULL, never expires) and a non-zero value is kept
// as-is. Passing a zero time.Time directly would be encoded by pgx as the
// non-NULL instant 0001-01-01T00:00:00Z, which RemoveExpired would then
// treat as long-expired.
func expiresAtPtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
