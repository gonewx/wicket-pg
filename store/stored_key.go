// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"crypto/sha256"
	"encoding/hex"
)

// storedKeyPrefix marks a handle column value as a digest. Migration 000008
// writes the same form and uses the prefix to skip converted rows.
const storedKeyPrefix = "sha256:"

// storedKey maps a bearer handle to the value kept in the handle column.
// Whoever holds an authorization code, a refresh or reference token, a device
// code or a CIBA request id can redeem it, so the database keeps only a
// digest. The handles are long random values, which makes an unsalted digest
// sufficient.
func storedKey(handle string) string {
	sum := sha256.Sum256([]byte(handle))
	return storedKeyPrefix + hex.EncodeToString(sum[:])
}
