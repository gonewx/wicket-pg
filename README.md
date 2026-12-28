# wicket-pg

PostgreSQL storage adapter for [wicket](https://github.com/gonewx/wicket).

## Status

The adapter implementation is complete: all eleven store types, the migrations entry point (eight migrations, `000001` through `000008`), and the wicket 7.1.0 conformance contract suites are in place and passing; every store's `ConformsTo()` returns `7.1.0` (`6.0.0` in v0.5.0). v0.7.0 (2026-12-27) targets wicket v0.30.0: for new installs, use v0.7.0. Its stores and schema are those of v0.6.0. Hosts that stay on wicket v0.27.0 through v0.29.0 use v0.6.0 (released 2026-12-26, suite 7.1.0), which added removal by user and migration `000008`, which fills the new subject columns. Hosts that stay on wicket v0.15.0 through v0.17.0 use v0.5.0 (released 2026-11-27, suite 6.0.0), which added migration `000007` (version columns for the device flow and CIBA request tables, and a `renewed` column for sessions), the version-guarded `DeviceFlowStore.UpdateByUserCode` and `BackchannelAuthenticationRequestStore.UpdateBackchannelAuthenticationRequest`, `DeviceFlowStore.TakeByDeviceCode`, and the atomic `SessionStore.RenewSession` / `SessionStore.TouchSession` that wicket v0.13.0 through v0.15.0 add to the ports. Hosts that stay on wicket v0.10.0 through v0.12.0 use v0.4.0 (released 2026-11-22, suite 4.0.0), which implements `RefreshTokenStore.RemoveOnlineRefreshTokensBySession` and adds no migration. Hosts that stay on wicket v0.8.0 use v0.3.0 (released 2026-11-22), which added the pushed authorization request store (`PushedAuthorizationRequestStore`, for wicket's optional PAR feature) with its migration `000005`, and the client registration store (`ClientRegistrationStore`, for wicket's dynamic client registration and the features that depend on it) with its migration `000006`. v0.2.1 corrects the v0.2.0 upgrade notes (refresh tokens issued by wicket v0.1.x must be backfilled before `RemoveExpired`) and changes no code or schema; v0.2.0 is the first release for wicket v0.8.0. See [CHANGELOG.md](CHANGELOG.md) for the upgrade notes. v0.1.0 through v0.1.3 are the existing wicket v0.1.x releases (v0.1.0 is unusable through the default Go module proxy due to a distribution split).

## Prerequisites

- wicket v0.30.0 (this module requires wicket v0.30.0, whose `storagetest`, `sessiontest` and `keymgmttest` suites report `SuiteVersion` 7.1.0; hosts that remain on wicket v0.27.0 through v0.29.0 keep using v0.6.0, hosts that remain on wicket v0.15.0 through v0.17.0 keep using v0.5.0, hosts that remain on wicket v0.10.0 through v0.12.0 keep using v0.4.0, hosts that remain on wicket v0.8.0 keep using v0.3.0, and hosts that remain on wicket v0.1.x keep using v0.1.3, the last release built for that line — see the upgrade sections)
- PostgreSQL 15+
- Go 1.27+ (from v0.1.3 onward the go directive names the release, `go 1.27`; v0.1.0 through v0.1.2 permanently carry the prerelease directive `go 1.27rc1` because published tags are immutable — a released 1.27.x toolchain satisfies both, since `1.27rc1` sorts before `1.27.0`)

## Quick Start

### Install

```bash
GOWORK=off go get github.com/gonewx/wicket-pg@v0.7.0
```

### Apply migrations

Create a `pgxpool.Pool` and call `migrations.Up` in your host startup sequence. Migrations are idempotent and never run automatically. Several instances may call `migrations.Up` at the same time: an advisory lock scoped to the schema serializes them. A build that is older than the schema gets `migrations.ErrUnknownVersion` instead of starting on it:

```go
import (
	"context"

	"github.com/gonewx/wicket-pg/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

pool, err := pgxpool.New(ctx, dsn)
if err != nil {
	// handle error
}

if err := migrations.Up(ctx, pool); err != nil {
	// handle error
}
```

`migrations.Down(ctx, pool)` reverts every applied migration in reverse order, `000001` included: it drops all tables and all stored data. It is a full teardown, not a way to undo a single migration such as `000004`.

### Inject the stores

Eleven store constructors are provided, one per wicket store port this adapter implements (`NewClientRegistrationStore` serves both `storage.ClientRegistrationStore` and `storage.ClientOriginLookup` on the same value). `NewPushedAuthorizationRequestStore` is needed only when the host enables wicket's PAR feature, which requires a `storage.PushedAuthorizationRequestStore` injected with `ServerConfig.SetPushedAuthorizationRequestStore` (or `SetPushedAuthorizationRequestStoreProvider`). `NewClientRegistrationStore` is needed only when the host enables dynamic client registration or a feature that depends on it, which requires a `storage.ClientRegistrationStore` that also implements `storage.ClientOriginLookup`, injected with `ServerConfig.SetClientRegistrationStore`; that store then serves every client read, so it replaces `SetClientStore`, `SetClients` and `SetClientsProvider`. Each takes the host-owned `*pgxpool.Pool` and a `*slog.Logger` (a nil logger falls back to `slog.Default()`):

```go
import (
	"log/slog"

	"github.com/gonewx/wicket-pg/store"
	"github.com/gonewx/wicket/di"
	"github.com/gonewx/wicket/storage"
)

root, err := di.NewRoot()
if err != nil {
	// handle error
}
cfg := root.ServerConfig()
var logger *slog.Logger // may be nil; falls back to slog.Default()

// The nine stores every host needs.
cfg.SetAuthorizationCodeStore(store.NewAuthorizationCodeStore(pool, logger))
cfg.SetRefreshTokenStore(store.NewRefreshTokenStore(pool, logger))
cfg.SetReferenceTokenStore(store.NewReferenceTokenStore(pool, logger))
cfg.SetUserConsentStore(store.NewUserConsentStore(pool, logger))
cfg.SetPersistedGrantStore(store.NewPersistedGrantStore(pool, logger))
cfg.SetDeviceFlowStore(store.NewDeviceFlowStore(pool, logger))
cfg.SetBackchannelAuthenticationRequestStore(store.NewBackchannelAuthenticationRequestStore(pool, logger))
cfg.SetSessionStore(store.NewSessionStore(pool, logger))
cfg.SetRecordStore(store.NewKeyRecordStore(pool, logger))

// How wicket keys the handles it gives to the stores; see "What the database
// holds". HandleStorageHashedOnly is for new deployments.
cfg.SetHandleStorage(storage.HandleStorageHashedOnly)

// Only with PAR, and only with dynamic client registration.
cfg.SetPushedAuthorizationRequestStore(store.NewPushedAuthorizationRequestStore(pool, logger))
cfg.SetClientRegistrationStore(store.NewClientRegistrationStore(pool, logger))
```

wicket also requires a distributed cache (`cfg.SetDistributedCache`), which this module does not provide. Set clients, scopes and signing credentials as wicket documents, then call `cfg.Freeze()`: it panics when a required store is missing or `SetHandleStorage` was not called. `tests/e2e/wicket_host_e2e_test.go` assembles a complete host this way.

### Read sessions from the primary

`SessionStore` has no cache and uses the pool you pass for reads and writes. wicket relies on `GetSession` returning the latest committed record. Since v0.29.0 it skips `TouchSession` while `Renewed` is less than a minute old, and `AddClientID` when the record it read already holds the client. If `GetSession` reads a lagging replica or a cache, a deleted session may pass as valid for up to a minute, and a session created again with the same id may miss a client, which is then not notified at logout.

The adapter cannot detect these deployments, so route session reads around them:

- a database proxy that sends `SELECT` statements to replicas
- your own `session.Store` wrapper that caches, or that reads and writes through different pools
- a connection string with several hosts and without `target_session_attrs=read-write`: some connections may reach a standby, where reads can be stale and writes fail

If you remove idle sessions by the `renewed` column, allow one more minute: with wicket v0.29.0 or later it may lag by that much.

### Reclaim expired records

Nothing is deleted in the background. Run a periodic job that calls `RemoveExpired(ctx, time.Now())` on the authorization code, refresh token, reference token, user consent, persisted grant, device flow, CIBA request and pushed authorization request stores, and `DeleteExpired(ctx, time.Now())` on the session store. Hosts coming from wicket v0.1.x must backfill refresh tokens first (see Upgrading from v0.1.x).

### What the database holds

The stores keep each handle as wicket passes it. With `storage.HandleStorageHashed` or `storage.HandleStorageHashedOnly`, wicket passes a hash of authorization codes, refresh tokens, reference tokens, device codes and user codes, so whoever reads the database cannot redeem them. These stay usable or readable:

- records written by v0.5.0 or earlier, or with `storage.HandleStorageRaw`: their key is the handle itself, until they expire or are rekeyed
- CIBA request ids and client notification tokens, in every mode
- the content of the records: claims, scopes, client and subject ids, persisted grant keys
- signing keys, unless they are protected as described next

Restrict access to the database and its backups accordingly.

Store failures are logged at Error level on that logger with the store method and the SQLSTATE or Go error type, without handles or stored content. wicket itself reports only the Go type of a store error, so alert on these records.

### Protect signing keys before using the key record store

`KeyRecordStore` stores each key record as wicket hands it over. By default wicket's data protection only encodes private keys, so anyone who can read one `key_records` row or a backup can recover the signing key. Before the first key record is written, and before `Freeze()`, turn on encryption:

```go
cfg.EnableDataProtection()
cfg.SetDataProtectionKey(key) // at least 32 random bytes, from your secret manager
```

Use the same key on every instance and keep it outside the database. Without `SetDataProtectionKey`, wicket generates a random key at startup, and records protected with it cannot be read after a restart or by another instance.

### Seed existing clients before enabling dynamic client registration

Once `SetClientRegistrationStore` is used, the client registration store is the only client source: wicket panics at `Freeze()` if `SetClientStore`, `SetClients` or `SetClientsProvider` is also used, and it has no option for static clients. Before switching, write every existing first-party or static client into `client_registrations` with one `RegisterClient` call per client. Do it in this order: freeze changes to the old client source, seed, then switch the configuration; during a rolling deployment, old and new instances read clients from different sources.

- Pass the `Client` as it is. The client is stored with `storage.EncodeClient`, which does not hash anything: each `Secret.Value` must already hold the hashed secret, never the plaintext, in the same hashed form as in `SetClients` (wicket's `utils.Sha256`, the form wicket's registration endpoint stores).
- `RegistrationAccessTokenDigest`: leave it empty (`""`), and wicket's client management endpoints (RFC 7592) refuse every request for that client; this is the recommended choice for first-party clients. Alternatively, generate a registration access token yourself, store `clientregistration.RegistrationAccessTokenDigest(token)` as the digest and keep the token on your side.
- `RegistrationTime`: use the client's original creation time or the time of seeding, not the zero value: the management responses report it as `client_id_issued_at`.
- Running the seeding again returns `storage.ErrDuplicateHandle` for each client already present; treat it as already seeded. It only means the id exists: a rerun does not update a client that has since changed in the source. To change a seeded client later, read it with `FindClientRegistration` and write it with `UpdateClientRegistration` and the revision you read.
- Stop on any error other than `storage.ErrDuplicateHandle`, and do not switch until every client has been seeded or already exists.
- Switching back to `SetClients` or `SetClientStore` later does not carry over clients registered or changed through dynamic client registration.
- A removed client id leaves a tombstone and cannot be seeded again.

## Upgrading from v0.6.0

v0.7.0 requires wicket v0.30.0. Read wicket's [CHANGELOG](https://github.com/gonewx/wicket/blob/v0.30.0/CHANGELOG.md) (sections `[0.28.0]` through `[0.30.0]`) first: v0.29.0 has breaking changes. There is no migration, and `ConformsTo()` stays `7.1.0`. Check that sessions are read from the primary (see Read sessions from the primary).

## Upgrading from v0.5.0

These steps lead to v0.6.0 and apply unchanged when you go straight to v0.7.0; then also read Upgrading from v0.6.0.

v0.6.0 requires wicket v0.27.0 and passes contract suite 7.1.0. Read wicket's [CHANGELOG](https://github.com/gonewx/wicket/blob/v0.27.0/CHANGELOG.md) (sections `[0.16.0]` through `[0.27.0]`) first.

1. Stop every v0.5.0 instance, then call `migrations.Up`. Migration `000008` adds the subject columns behind removal by user and fills them from the stored records. A row that v0.5.0 writes afterwards has no subject: removing a user's grants misses it and reports no error.
2. The migration rewrites five tables (authorization codes, refresh tokens, reference tokens, device codes, CIBA requests) in one transaction. On large tables use a maintenance window and reclaim expired records first; coming from v0.1.x, not refresh tokens before their backfill.
3. Call `cfg.SetHandleStorage(storage.HandleStorageHashed)`. It finds the tokens issued before the upgrade and hashes the keys of new ones. Do not use `HandleStorageHashedOnly` while records keyed by their handle remain.
4. Hosts that compare `ConformsTo()` with a literal must expect `7.1.0`.
5. `PersistedGrantStore.GetAll` and `RemoveAll` refuse a filter without conditions.

Rolling back to v0.5.0 leaves the schema as it is, but first delete the records whose `handle` starts with `wicketh1_` in the authorization code, refresh token, reference token and device code tables; their holders authorize again. wicket v0.25.0 and earlier accepts such a key as a handle and misses these records on revocation. After rolling forward again, revert `000008` alone and call `migrations.Up` once more, as described in `docs/deployment-guide.md`, so that rows written in between get their subject.

wicket's guide has optional SQL that hashes the keys of old records. Its key `UPDATE` works on the `handle` columns here. Its `RotatedTo` `UPDATE` and the count of links do not: this module stores records encoded. Without rewriting those links, stay on `HandleStorageHashed`, which follows both forms.

## Upgrading from v0.4.x

This section and the ones below lead to v0.5.0. To go further, continue with Upgrading from v0.5.0.

v0.5.0 requires wicket v0.15.0, so upgrading the module raises your host's wicket requirement to that version; read wicket's [CHANGELOG](https://github.com/gonewx/wicket/blob/v0.15.0/CHANGELOG.md) (sections `[0.11.0]` through `[0.15.0]`) before upgrading. There is no v0.4.x-compatible release for wicket v0.13.0 or v0.14.0 (suite 5.0.0); go straight to wicket v0.15.0. On the adapter side:

1. Stop every writer still running a v0.4.x build before applying the migration. A v0.4.x session writer keeps `Renewed` and `Expires` in the payload only, while v0.5.0 reads them from the columns and writes renewals to the columns only; a v0.4.x device flow or CIBA writer updates without bumping the new version column. Mixed v0.4.x / v0.5.0 traffic therefore loses renewals and weakens the version guard.
2. Upgrade the module to v0.5.0 with `go get`, then call `migrations.Up(ctx, pool)` to apply migration `000007` before any v0.5.0 store serves traffic. It adds `version` to `device_codes` and `backchannel_auth_requests` (existing rows start at version 1) and `renewed` to `sessions`, backfilled from each session's payload in the same transaction. It adds no index and rewrites only the `sessions` table.
3. Every store's `ConformsTo()` now returns `6.0.0`. A host that compares it with the suite constants it builds against needs no change; a host that compares it with a hard-coded `4.0.0` must update that value.
4. `DeviceFlowStore.UpdateByUserCode` and `BackchannelAuthenticationRequestStore.UpdateBackchannelAuthenticationRequest` take the version the caller read and fail with `storage.ErrVersionConflict` when it no longer matches; updating a missing user code or request id now fails with `storage.ErrNotFound` instead of succeeding as a no-op. Hosts that call these stores directly (for example to write a CIBA approval) must pass the version they read and re-read on conflict.
5. Session store error texts no longer carry the session id.

Backing out `000007` with its down file drops the new columns; any renewal written by v0.5.0 lives only in those columns and is lost. As with `000004`, do not use `migrations.Down` to back out a single migration — it reverts every migration and deletes all data.

If your host must stay on wicket v0.10.0 through v0.12.0, stay on v0.4.0: it cannot be combined with wicket v0.13.0 or later, whose port signatures changed.

## Upgrading from v0.3.x

These notes describe the v0.3.x → v0.4.0 step; moving on to v0.5.0 then follows Upgrading from v0.4.x (a v0.3.x host can do both in one `go get` and one `migrations.Up`). v0.4.0 requires wicket v0.10.0; read wicket's [CHANGELOG](https://github.com/gonewx/wicket/blob/v0.10.0/CHANGELOG.md) for the changes between v0.8.0 and v0.10.0 before upgrading. On the adapter side:

- v0.4.0 adds no migration and no backfill.
- Every store's `ConformsTo()` returns `4.0.0` in v0.4.0 (`6.0.0` from v0.5.0). A host that compares it with the suite constants it builds against needs no change; a host that compares it with a hard-coded `3.0.0` must update that value.
- `RefreshTokenStore.RemoveOnlineRefreshTokensBySession` removes the refresh tokens of a session whose scopes do not hold the exact element `offline_access` (`offline_access_extended` does not count) and keeps offline tokens. wicket calls it at logout when `ServerConfig.SetRevokeOnlineRefreshTokensOnLogout(true)` or the high security profile is in effect. It reaches only tokens stored with a session: wicket records the session on online refresh tokens while that switch is in effect, so tokens issued before it was turned on, and tokens stored without a session (`session_id` is `NULL`, for example tokens issued by wicket v0.1.x), are never selected. wicket's built-in issuance creates refresh tokens only when `offline_access` was requested; the switch concerns online tokens written by your own services, extension grants or migrated data. The scopes are judged from each stored token, so no migration is needed.

If your host must stay on wicket v0.8.0, stay on v0.3.0: it cannot be combined with wicket v0.10.0, whose refresh token port has the additional method.

## Upgrading from v0.2.x

Upgrade the module to v0.5.0 with `go get` (it requires wicket v0.15.0; see Upgrading from v0.4.x and v0.3.x), then call `migrations.Up(ctx, pool)`. v0.3.0 adds migrations `000005` and `000006`, which each create one new table (`pushed_authorization_requests` and `client_registrations`); they touch no existing table and need no backfill. A host that enables PAR must call `PushedAuthorizationRequestStore.RemoveExpired` periodically; wicket does not reclaim these records for it. A host that enables dynamic client registration must seed its existing clients first (see above).

## Upgrading from v0.1.x

Moving the host from wicket v0.1.x to v0.15.0 brings its own changes; read wicket's [CHANGELOG](https://github.com/gonewx/wicket/blob/v0.15.0/CHANGELOG.md) before upgrading. v0.2.x adds migration `000004`, which gives the authorization code, refresh token and reference token tables visible `client_id` / `session_id` columns and the device code table a visible `session_id` column, indexes them (plus `user_consents.client_id`), and backfills existing rows from their payload. The removal-by-client and removal-by-session methods rely on these columns.

1. Stop every writer still running a v0.1.x build. A v0.1.x build writing after `000004` leaves the new columns `NULL` on insert and stale on update; the backfill runs only once, inside the migration, so those rows would be silently missed by later removals by client or session.
2. Run the NUL pre-check from `docs/deployment-guide.md` section 6.2 on the authorization code, refresh token, reference token and device code tables, and clear any hits: a payload holding `\u0000` makes `000004` fail and roll back.
3. Upgrade the module to v0.5.0 (which requires wicket v0.15.0), then call `migrations.Up(ctx, pool)` to apply migration 000004 before any v0.5.0 store serves traffic. The same `Up` also applies `000005` and `000006`, which each create one new table and need no backfill, and `000007` (see Upgrading from v0.4.x). On large tables, run it in a maintenance window: it rewrites four tables in one transaction. Expired authorization codes, reference tokens and device codes may be reclaimed with their store's `RemoveExpired` first; refresh tokens may not.
4. Before starting the v0.5.0 writers, disable every automatic call your host makes to `RefreshTokenStore.RemoveExpired` (startup sequence, cron job, timer); re-enable it only after the backfill's confirmation query in section 6.4 returns no rows. Then start the v0.5.0 writers.
5. Backfill refresh tokens issued by wicket v0.1.x before reclaiming any. Do not call `RemoveExpired` on refresh tokens before the backfill: wicket v0.1.x never sets their `CreationTime` or `Lifetime`, so their derived expiry is in year 1 and `RemoveExpired` deletes every one of them, valid or not. The recipe (select with `expires_at < '0002-01-01'`, then `GetRefreshToken`, set `CreationTime` / `Lifetime`, `UpdateRefreshToken` with the version read) is in `docs/deployment-guide.md` section 6.4. These tokens also carry no session, so neither `RemoveRefreshTokensBySession` nor `RemoveOnlineRefreshTokensBySession` removes them. If you already called `RemoveExpired` on refresh tokens, the deleted tokens can only be restored from a backup, or their holders must authorize again.

If your host must keep wicket v0.1.x, stay on v0.1.3: v0.2.x and v0.3.x require wicket v0.8.0, v0.4.0 requires wicket v0.10.0 and v0.5.0 requires wicket v0.15.0, and adding any of them raises your host's wicket requirement to that version. On wicket v0.1.x, do not call `RefreshTokenStore.RemoveExpired`: those refresh tokens have no expiry, so it deletes all of them. Do not use `migrations.Down` to back out `000004` — it reverts every migration and deletes all data. See `docs/deployment-guide.md` for the pre-upgrade check, the refresh token backfill, the rollback procedure and the operational notes.

## License

MIT License. See LICENSE file for details.

## Provenance

This is an independent original work. See PROVENANCE.md for the full lineage statement.
