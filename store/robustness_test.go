// Copyright 2026 Decker.
// This file is part of wicket-pg, an independent original work.

package store

import (
	"reflect"
	"testing"

	"github.com/gonewx/wicket/keymgmt/keymgmttest"
	"github.com/gonewx/wicket/session/sessiontest"
	"github.com/gonewx/wicket/storage/models"
	"github.com/gonewx/wicket/storage/storagetest"
)

// TestNilRecordIsAnError calls every store method that takes a record with
// a nil one: the call must return an error before it reaches the pool.
func TestNilRecordIsAnError(t *testing.T) {
	log := discardLogger()
	called := 0
	for _, s := range []any{
		NewAuthorizationCodeStore(nil, log), NewRefreshTokenStore(nil, log), NewReferenceTokenStore(nil, log),
		NewUserConsentStore(nil, log), NewPersistedGrantStore(nil, log), NewDeviceFlowStore(nil, log),
		NewBackchannelAuthenticationRequestStore(nil, log), NewPushedAuthorizationRequestStore(nil, log),
		NewClientRegistrationStore(nil, log), NewSessionStore(nil, log), NewKeyRecordStore(nil, log),
	} {
		v := reflect.ValueOf(s)
		for i := range v.NumMethod() {
			fn := v.Method(i).Type()
			args := probeArgs(t, fn)
			takesRecord := false
			for j := range fn.NumIn() {
				if fn.In(j).Kind() == reflect.Pointer {
					args[j] = reflect.Zero(fn.In(j))
					takesRecord = true
				}
			}
			if !takesRecord {
				continue
			}
			called++
			t.Run(v.Type().Elem().Name()+"."+v.Type().Method(i).Name, func(t *testing.T) {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("panicked: %v", r)
					}
				}()
				out := v.Method(i).Call(args)
				if out[len(out)-1].IsNil() {
					t.Error("nil record accepted, want an error")
				}
			})
		}
	}
	if called == 0 {
		t.Fatal("no method takes a record")
	}
}

func TestDecodeRefusesUnknownContainer(t *testing.T) {
	for name, container := range map[string]string{
		"newer version": `{"version":2,"dataProtected":false,"payload":"e30="}`,
		"no version":    `{"dataProtected":false,"payload":"e30="}`,
		"protected":     `{"version":1,"dataProtected":true,"payload":"e30="}`,
	} {
		var out models.Consent
		if err := (payloadCodec{}).decode([]byte(container), &out); err == nil {
			t.Errorf("%s: decoded, want an error", name)
		}
	}
}

// TestVerifiedSuiteVersionMatchesSuites pins the credential to the suites
// this module is tested with. The constant is the module's own, so a host
// that builds it with another wicket release can see the difference.
func TestVerifiedSuiteVersionMatchesSuites(t *testing.T) {
	for name, suite := range map[string]string{
		"storagetest": storagetest.SuiteVersion, "sessiontest": sessiontest.SuiteVersion, "keymgmttest": keymgmttest.SuiteVersion,
	} {
		if verifiedSuiteVersion != suite {
			t.Errorf("verifiedSuiteVersion = %q, %s.SuiteVersion = %q: verify the stores, then move the constant",
				verifiedSuiteVersion, name, suite)
		}
	}
}
