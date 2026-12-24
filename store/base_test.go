// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"io"
	"log/slog"
	"testing"
)

func TestNewBaseNilLoggerFallsBackToDefault(t *testing.T) {
	b := newBase(nil, nil)
	if b.logger != slog.Default() {
		t.Errorf("newBase(nil, nil).logger = %v, want slog.Default()", b.logger)
	}
	if b.pool.Pool != nil {
		t.Errorf("newBase(nil, nil).pool = %v, want nil", b.pool)
	}
	if b.codec == nil {
		t.Error("newBase(nil, nil).codec is nil, want a codec reference")
	}
}

func TestNewBasePreservesInjectedLogger(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	b := newBase(nil, logger)
	if b.logger != logger {
		t.Errorf("newBase(nil, logger).logger = %v, want the injected logger", b.logger)
	}
}

func TestNullIfEmptyMapsEmptyToNil(t *testing.T) {
	if got := nullIfEmpty(""); got != nil {
		t.Errorf("nullIfEmpty(\"\") = %q, want nil (stored as NULL)", *got)
	}
}

func TestNullIfEmptyKeepsNonEmptyValue(t *testing.T) {
	got := nullIfEmpty("client-1")
	if got == nil {
		t.Fatal("nullIfEmpty(\"client-1\") = nil, want a pointer to the value")
	}
	if *got != "client-1" {
		t.Errorf("nullIfEmpty(\"client-1\") = %q, want %q", *got, "client-1")
	}
}
