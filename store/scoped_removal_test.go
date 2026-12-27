// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"context"
	"testing"
)

// TestScopedRemovalEmptyArgumentIssuesNoSQL pins the empty-argument short
// circuit of every removal by client, session or subject: each store is built on a
// nil pool, so any attempt to reach the database would panic. Returning
// (0, nil) without panicking is the observable evidence that no SQL is issued
// for an empty argument.
func TestScopedRemovalEmptyArgumentIssuesNoSQL(t *testing.T) {
	codes := NewAuthorizationCodeStore(nil, discardLogger())
	refresh := NewRefreshTokenStore(nil, discardLogger())
	reference := NewReferenceTokenStore(nil, discardLogger())
	consents := NewUserConsentStore(nil, discardLogger())
	devices := NewDeviceFlowStore(nil, discardLogger())
	ciba := NewBackchannelAuthenticationRequestStore(nil, discardLogger())

	// pair passes the empty argument in either position and in both.
	pair := func(remove func(ctx context.Context, subjectId, clientId string) (int, error)) func(context.Context, string) (int, error) {
		return func(ctx context.Context, arg string) (int, error) {
			for _, p := range [][2]string{{arg, "client"}, {"subject", arg}} {
				if n, err := remove(ctx, p[0], p[1]); n != 0 || err != nil {
					return n, err
				}
			}
			return remove(ctx, arg, arg)
		}
	}

	cases := []struct {
		name   string
		remove func(ctx context.Context, arg string) (int, error)
	}{
		{"RemoveAuthorizationCodesByClient", codes.RemoveAuthorizationCodesByClient},
		{"RemoveAuthorizationCodesBySession", codes.RemoveAuthorizationCodesBySession},
		{"RemoveRefreshTokensByClient", refresh.RemoveRefreshTokensByClient},
		{"RemoveRefreshTokensBySession", refresh.RemoveRefreshTokensBySession},
		{"RemoveOnlineRefreshTokensBySession", refresh.RemoveOnlineRefreshTokensBySession},
		{"RemoveReferenceTokensByClient", reference.RemoveReferenceTokensByClient},
		{"RemoveReferenceTokensBySession", reference.RemoveReferenceTokensBySession},
		{"RemoveUserConsentsByClient", consents.RemoveUserConsentsByClient},
		{"RemoveDeviceCodesBySession", devices.RemoveDeviceCodesBySession},
		{"RemoveAuthorizationCodesBySubject", codes.RemoveAuthorizationCodesBySubject},
		{"RemoveAuthorizationCodesBySubjectAndClient", pair(codes.RemoveAuthorizationCodesBySubjectAndClient)},
		{"RemoveRefreshTokensBySubject", refresh.RemoveRefreshTokensBySubject},
		{"RemoveRefreshTokensBySubjectAndClient", pair(refresh.RemoveRefreshTokensBySubjectAndClient)},
		{"RemoveReferenceTokensBySubject", reference.RemoveReferenceTokensBySubject},
		{"RemoveUserConsentsBySubject", consents.RemoveUserConsentsBySubject},
		{"RemoveDeviceCodesBySubject", devices.RemoveDeviceCodesBySubject},
		{"RemoveDeviceCodesBySubjectAndClient", pair(devices.RemoveDeviceCodesBySubjectAndClient)},
		{"RemoveBackchannelAuthenticationRequestsBySubject", ciba.RemoveBackchannelAuthenticationRequestsBySubject},
		{"RemoveBackchannelAuthenticationRequestsBySubjectAndClient", pair(ciba.RemoveBackchannelAuthenticationRequestsBySubjectAndClient)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("%s(\"\") reached the pool: %v", tc.name, r)
				}
			}()
			n, err := tc.remove(t.Context(), "")
			if n != 0 || err != nil {
				t.Errorf("%s(\"\") = (%d, %v), want (0, nil)", tc.name, n, err)
			}
		})
	}
}
