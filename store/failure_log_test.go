// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gonewx/wicket/keymgmt"
	"github.com/gonewx/wicket/session"
	"github.com/gonewx/wicket/storage"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const probeCredential = "credential-value"

// TestEveryStoreMethodLogsItsFailure calls every exported store method that
// returns an error against a database that refuses connections. Each call
// must fail, log exactly one ERROR record, and keep the arguments out of it.
func TestEveryStoreMethodLogsItsFailure(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://u:p@127.0.0.1:1/none?sslmode=disable")
	if err != nil {
		t.Fatalf("build pool: %v", err)
	}
	t.Cleanup(pool.Close)
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelError}))

	errType := reflect.TypeFor[error]()
	called := 0
	for _, s := range []any{
		NewAuthorizationCodeStore(pool, logger),
		NewRefreshTokenStore(pool, logger),
		NewReferenceTokenStore(pool, logger),
		NewUserConsentStore(pool, logger),
		NewPersistedGrantStore(pool, logger),
		NewDeviceFlowStore(pool, logger),
		NewBackchannelAuthenticationRequestStore(pool, logger),
		NewPushedAuthorizationRequestStore(pool, logger),
		NewClientRegistrationStore(pool, logger),
		NewSessionStore(pool, logger),
		NewKeyRecordStore(pool, logger),
	} {
		v := reflect.ValueOf(s)
		for i := range v.NumMethod() {
			m := v.Type().Method(i)
			if m.Type.NumOut() == 0 || m.Type.Out(m.Type.NumOut()-1) != errType {
				continue
			}
			name := v.Type().Elem().Name() + "." + m.Name
			called++
			t.Run(name, func(t *testing.T) {
				buf.Reset()
				out := v.Method(i).Call(probeArgs(t, v.Method(i).Type()))
				if out[len(out)-1].IsNil() {
					t.Fatal("call succeeded without a database")
				}
				logged := buf.String()
				if n := strings.Count(logged, "level=ERROR"); n != 1 {
					t.Fatalf("ERROR records = %d, want 1: %q", n, logged)
				}
				if strings.Contains(logged, probeCredential) {
					t.Errorf("log carries an argument value: %q", logged)
				}
			})
		}
	}
	if called == 0 {
		t.Fatal("no store methods found")
	}
}

func probeArgs(t *testing.T, fn reflect.Type) []reflect.Value {
	t.Helper()
	args := make([]reflect.Value, 0, fn.NumIn())
	for i := range fn.NumIn() {
		in := fn.In(i)
		switch {
		case in == reflect.TypeFor[context.Context]():
			args = append(args, reflect.ValueOf(t.Context()))
		case in == reflect.TypeFor[time.Time]():
			args = append(args, reflect.ValueOf(time.Unix(1754000000, 0)))
		case in.Kind() == reflect.String:
			args = append(args, reflect.ValueOf(probeCredential))
		case in == reflect.TypeFor[*storage.PersistedGrantFilter]():
			args = append(args, reflect.ValueOf(&storage.PersistedGrantFilter{SubjectId: probeCredential}))
		case in.Kind() == reflect.Pointer:
			args = append(args, reflect.New(in.Elem()))
		default:
			args = append(args, reflect.Zero(in))
		}
	}
	return args
}

func TestLogFailureNamesTheDatabaseCause(t *testing.T) {
	var buf bytes.Buffer
	b := newBase(nil, slog.New(slog.NewTextHandler(&buf, nil)))
	err := fmt.Errorf("outer: %w", &pgconn.PgError{
		Code: "42P01", TableName: "refresh_tokens", ConstraintName: "refresh_tokens_pkey",
		Message: "message " + probeCredential, Detail: "Key (handle)=(" + probeCredential + ")",
	})
	b.logFailure("RefreshTokenStore.GetRefreshToken", &err)
	logged := buf.String()
	for _, want := range []string{"level=ERROR", "RefreshTokenStore.GetRefreshToken", "42P01", "refresh_tokens_pkey"} {
		if !strings.Contains(logged, want) {
			t.Errorf("log %q does not contain %q", logged, want)
		}
	}
	if strings.Contains(logged, probeCredential) {
		t.Errorf("log carries server text that can hold a key value: %q", logged)
	}
}

func TestLogFailureSkipsExpectedOutcomes(t *testing.T) {
	for _, expected := range []error{
		nil, context.Canceled,
		storage.ErrNotFound, storage.ErrDuplicateHandle, storage.ErrVersionConflict,
		session.ErrSessionNotFound,
		keymgmt.ErrRecordNotFound, keymgmt.ErrDuplicateKey, keymgmt.ErrVersionConflict,
	} {
		var buf bytes.Buffer
		b := newBase(nil, slog.New(slog.NewTextHandler(&buf, nil)))
		err := expected
		if err != nil {
			err = fmt.Errorf("wrapped: %w", expected)
		}
		b.logFailure("op", &err)
		if buf.Len() != 0 {
			t.Errorf("%v was logged as a failure: %q", expected, buf.String())
		}
	}
	var buf bytes.Buffer
	b := newBase(nil, slog.New(slog.NewTextHandler(&buf, nil)))
	err := errors.New("anything else")
	b.logFailure("op", &err)
	if buf.Len() == 0 {
		t.Error("an unexpected error was not logged")
	}
}
