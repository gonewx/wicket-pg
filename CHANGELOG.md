# Changelog

All notable changes to this project are documented in this file; releases before 0.2.0 are summarized briefly. Versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.7.0] - 2026-12-27

The stores and the schema are unchanged from 0.6.0, and there is no migration.

### Changed

- Requires wicket v0.30.0 (0.6.0 requires v0.27.0). The contract suites are still 7.1.0. Read wicket's CHANGELOG, sections `[0.28.0]` through `[0.30.0]`, before upgrading: v0.29.0 has breaking changes. To stay on an earlier wicket, keep 0.6.0.
- This raises the indirect dependency `golang.org/x/crypto` to v0.59.0. Vulnerability scanners reported four issues in SSH and OpenPGP packages of the earlier version, which this module does not use.

### Documentation

- The README and the deployment guide state that sessions must be read from the primary, and which deployments break this. It matters from wicket v0.29.0, which no longer writes to the session on every request.
- The comment in `go.mod` no longer names an outdated wicket version.

## [0.6.0] - 2026-12-26

This release targets wicket v0.27.0 (contract suite 7.1.0) and requires it. 0.5.0 does not build with wicket v0.18.0 or later; hosts that stay on wicket v0.15.0 through v0.17.0 keep using it.

### Upgrading from 0.5.0

- **Stop every 0.5.0 instance, then run `migrations.Up`.** `000008` rewrites five tables in one transaction to fill the new subject columns. Rows that 0.5.0 writes afterwards have no subject, and removal by user misses them without an error.
- **Call `ServerConfig.SetHandleStorage`**, which wicket now requires: `storage.HandleStorageHashed` for an existing deployment.
- **Before a rollback to 0.5.0, delete the records whose `handle` starts with `wicketh1_`.** wicket v0.25.0 and earlier accepts such a key as a handle.

### Added

- Removal by user: `Remove...BySubject` on the authorization code, refresh token, reference token, user consent, device flow and CIBA request stores, and `Remove...BySubjectAndClient` on all of these but the reference token and user consent stores, which have `RemoveReferenceTokens` and `RemoveUserConsent` for it.
- Migration `000008_subject_columns`: `subject_id` on five tables, `client_id` on `device_codes` and `backchannel_auth_requests`, and an index on both columns.
- Removing a user's refresh tokens waits for refresh tokens of that user that are being stored, so a rotation running at the same time leaves none behind.

### Security

- The device flow store no longer logs a prefix of the user code at Debug level; it was most of the code.
- Requires pgx v5.13.0 (0.5.0 requires v5.10.0). pgx v5.12.0 fixes GHSA-j38q-h3ph-jjpq and GHSA-95fj-3fxw-g62g, v5.13.0 fixes GHSA-w9rp-vfrh-q8vv.
- The README and the deployment guide state that hosts using `KeyRecordStore` must enable wicket's data protection with a key of their own. Without it, the signing key can be recovered from one `key_records` row.

### Changed

- `PersistedGrantStore.GetAll` and `RemoveAll` return an error for a nil filter or one without any condition. Before, such a filter selected every grant, and `RemoveAll` deleted them all.
- `migrations.Up` and `migrations.Down` return the new `migrations.ErrUnknownVersion`, and change nothing, when `schema_migrations` records a version the build does not carry. A host rolled back to an older build no longer starts on a newer schema.
- A failed store operation is logged at Error level with the store method and the SQLSTATE or Go error type, without handles or stored content. Missing records, duplicates, version conflicts and cancelled callers are not logged.
- `ConformsTo()` returns the suite version this module was verified against, `7.1.0`. Before, it returned the constant of whatever wicket version the host built with, so a comparison could never fail.
- A payload container of an unknown version, or one marked as data protected, is a decode error.
- A GitHub Release is created only after CI passed on the tagged commit. CI covers PostgreSQL 15 through 18, the race detector, a linter and a vulnerability scan.

### Fixed

- Concurrent redemptions and updates return the documented errors when the database defaults to REPEATABLE READ or SERIALIZABLE; before, they failed with SQLSTATE 40001.
- A nil record returns an error instead of a panic.
- `ReferenceTokenStore.RemoveReferenceTokens` is one `DELETE` on the subject and client columns, and matches a token with several `sub` claims by the first. Before, it decoded the whole table, and one undecodable record of any client failed every revocation.
- Several hosts can call `migrations.Up` at the same time; before, all but one could fail on an empty database or with a migration pending. Builds up to 0.5.0 do not take the lock.
- Looking up a handle that contains a NUL or invalid UTF-8 returns the not-found error (an empty slice from `FindClientsByAllowedOrigin`) instead of a database error.
- Writes work with pgx's `exec` and `simple_protocol` query modes, which failed with SQLSTATE 22P02.

## [0.5.0] - 2026-11-27

This release targets wicket v0.15.0 and requires it; hosts that stay on wicket v0.10.0 through v0.12.0 keep using 0.4.0. There is no release for wicket v0.13.0 or v0.14.0 (suite 5.0.0). It adds migration `000007`; the go directive stays `go 1.27`.

### Upgrading from 0.4.x

- **Upgrading raises the host's wicket requirement to v0.15.0.** wicket v0.13.0 changes the device flow and CIBA request port signatures and v0.15.0 adds two session port methods, so 0.4.0 cannot be combined with wicket v0.13.0 or later and this release cannot be combined with wicket v0.12.0 or earlier. Read wicket's CHANGELOG for its own changes between v0.10.0 and v0.15.0 (`[0.11.0]` through `[0.15.0]`): https://github.com/gonewx/wicket/blob/v0.15.0/CHANGELOG.md
- **Stop every 0.4.x writer, then run `go get` and `migrations.Up`.** `000007` adds `version` to `device_codes` and `backchannel_auth_requests` (existing rows start at 1) and `renewed` to `sessions`, backfilled from each session's payload in the same transaction; it adds no index and rewrites only `sessions`. Apply it before any 0.5.0 store serves traffic, and do not run 0.4.x and 0.5.0 writers side by side: 0.4.x keeps session times in the payload only while 0.5.0 reads and renews them in the columns, and 0.4.x updates device flow and CIBA rows without bumping the version.
- **`ConformsTo()` returns `6.0.0`.** A host that compares it with the suite constants it builds against needs no change; a host that compares it with a hard-coded `4.0.0` must update that value.
- **Direct callers of the device flow and CIBA stores pass the version they read.** Updating a missing user code or request id now fails with `storage.ErrNotFound` instead of succeeding as a no-op, and a stale version fails with `storage.ErrVersionConflict`; re-read and retry.
- **Backing out.** The `000007` down file drops the new columns; renewals written by 0.5.0 live only in `sessions.renewed` / `sessions.expires` and the payload keeps the value of the last full write, so they are lost. `migrations.Down` reverts every migration and deletes all data.

### Added

- Migration `000007_version_guards_session_renewed`.
- `DeviceFlowStore.TakeByDeviceCode(ctx, deviceCode)`: one `DELETE ... RETURNING` removes the row carrying both codes and returns the record; of concurrent takes exactly one succeeds, the others and a missing code get `(nil, storage.ErrNotFound)`. Expiry is not judged.
- `SessionStore.RenewSession(ctx, sessionID, renewed, expires)`: one `UPDATE ... RETURNING` sets only `Renewed` and `Expires` and returns the renewed record, including client ids appended concurrently by `AddClientID`. Expired sessions are renewed too; a missing session returns `(nil, session.ErrSessionNotFound)`.
- `SessionStore.TouchSession(ctx, sessionID, renewed)`: one `UPDATE` sets only `Renewed`, without rewriting the payload, the client ids or a concurrently renewed `Expires`; a missing session returns `session.ErrSessionNotFound`.

### Changed

- Requires wicket v0.15.0 (0.4.0 requires wicket v0.10.0).
- `DeviceFlowStore.UpdateByUserCode(ctx, userCode, data, expectedVersion)` and `BackchannelAuthenticationRequestStore.UpdateBackchannelAuthenticationRequest(ctx, requestID, data, expectedVersion)` are version-guarded: the record is replaced only when the stored version equals `expectedVersion`, the version becomes `expectedVersion+1` and is written back to `data.Version`; a mismatch returns `storage.ErrVersionConflict` with the record unchanged, a missing key returns `storage.ErrNotFound` and creates nothing. Stores write version 1 and write it back to the caller; reads take `Version` from the column.
- Session reads take `Renewed` and `Expires` from the `renewed` / `expires` columns (NULL is the zero time), as they already took `ClientIDs` from `client_ids`; `CreateSession` and `UpdateSession` write both columns. The columns hold microseconds, so these two times read back truncated to the microsecond.
- Session store error texts no longer include the session id; wicket v0.15.0 redacts storage errors anyway, and the id is a credential-like value.
- All eleven stores report the `SuiteVersion` of the wicket v0.15.0 `storagetest`, `sessiontest` and `keymgmttest` suites, `6.0.0`, and pass those suites on PostgreSQL 15. The session suite now also runs its MAY cases (`WithMay`), including the concurrent `RenewSession` / `TouchSession` / `AddClientID` races; the case that kept it MUST-only (`LazyExpiryReclaimsOnRead`) was removed in suite 5.0.0. The persisted grant (`RemoveAllBySubjectOnly`), refresh token (`UpdateMissingHandleNotFound`) and client registration cases added in 5.0.0 passed without code changes.

## [0.4.0] - 2026-11-22

This release targets wicket v0.10.0 and requires it; hosts that stay on wicket v0.8.0 keep using 0.3.0. It adds no store and no migration, and the schema is unchanged; the go directive stays `go 1.27`.

### Upgrading from 0.3.x

- **Upgrading raises the host's wicket requirement to v0.10.0.** wicket v0.10.0 adds a method to `storage.RefreshTokenStore`, so 0.3.0 cannot be combined with it and this release cannot be combined with wicket v0.8.0. Read wicket's CHANGELOG for its own changes between v0.8.0 and v0.10.0: https://github.com/gonewx/wicket/blob/v0.10.0/CHANGELOG.md
- **Run `go get`; nothing else is needed on the database.** There is no new migration and no backfill. Calling `migrations.Up(ctx, pool)` at startup as before is enough.
- **`ConformsTo()` returns `4.0.0`.** A host that compares it with the suite constants it builds against needs no change; a host that compares it with a hard-coded `3.0.0` must update that value.

### Added

- `RefreshTokenStore.RemoveOnlineRefreshTokensBySession(ctx, sessionId)`, the wicket v0.10.0 port method behind revoking a session's online refresh tokens at logout (`ServerConfig.SetRevokeOnlineRefreshTokensOnLogout`, or the high security profile). It removes every refresh token whose session is `sessionId` and whose `AuthorizedScopes` does not hold the exact element `offline_access`, and returns the count. Offline tokens are kept; a scope that only contains the text, such as `offline_access_extended`, does not make a token offline; tokens whose scopes are absent, null or empty are online. An empty `sessionId` returns `(0, nil)` without querying, and tokens stored without a session are never selected. Only tokens that recorded their session are reached: wicket records it on online refresh tokens while the switch is in effect, and its built-in issuance creates refresh tokens only when `offline_access` was requested, so the switch concerns online tokens written by a host's own services, extension grants or migrated data. The session's tokens are locked and their scopes are judged from the stored payload in one transaction, without a new column, so no migration is needed; if any of them cannot be decoded, nothing is removed and the error is returned.

### Changed

- Requires wicket v0.10.0 (0.3.0 requires wicket v0.8.0).
- All eleven stores report the `SuiteVersion` of the wicket v0.10.0 `storagetest`, `sessiontest` and `keymgmttest` suites, `4.0.0`, and pass those suites on PostgreSQL 15. Only the refresh token suite gained a case (`RemoveOnlineBySessionIsolated`); the session and key management suites changed only their version.

## [0.3.0] - 2026-11-22

This release adds PostgreSQL stores for two optional wicket v0.8.0 ports: pushed authorization requests (PAR) and dynamic client registration. It still requires wicket v0.8.0; the go directive stays `go 1.27`. Existing stores, their schema and the Go API are unchanged.

### Upgrading from 0.2.x

- **Run `go get`, then `migrations.Up`.** Upgrade the module with `GOWORK=off go get github.com/gonewx/wicket-pg@v0.3.0`, then call `migrations.Up(ctx, pool)` to apply `000005` and `000006`. Each creates one new table and touches no existing table; neither needs a backfill. A host that enables PAR must call `PushedAuthorizationRequestStore.RemoveExpired` periodically; wicket does not reclaim these records for it.
- **Seed existing clients before enabling dynamic client registration.** Once `ServerConfig.SetClientRegistrationStore` is used, the client registration store is the only client source: wicket panics at `Freeze()` if `SetClientStore`, `SetClients` or `SetClientsProvider` is also used, and it has no option for static clients. Before switching, call `RegisterClient` once for each existing first-party or static client. Do it in this order: freeze changes to the old client source, seed, then switch the configuration; during a rolling deployment, old and new instances read clients from different sources.
  - Pass the `Client` as it is. The codec does not hash anything: each `Secret.Value` must already hold the hashed secret, never the plaintext, in the same hashed form as in `SetClients` (wicket's `utils.Sha256`, the form wicket's registration endpoint stores).
  - `RegistrationAccessTokenDigest`: leave it empty (`""`), and wicket's client management endpoints (RFC 7592) refuse every request for that client; this is the recommended choice for first-party clients. Alternatively, generate a registration access token yourself, store `clientregistration.RegistrationAccessTokenDigest(token)` as the digest and keep the token on your side.
  - `RegistrationTime`: use the client's original creation time or the time of seeding, not the zero value: the management responses report it as `client_id_issued_at`.
  - Running the seeding again returns `storage.ErrDuplicateHandle` for each client already present; treat it as already seeded. It only means the id exists: a rerun does not update a client that has since changed in the source. To change a seeded client later, use `FindClientRegistration` and then `UpdateClientRegistration` with the revision you read.
  - Stop on any error other than `storage.ErrDuplicateHandle`, and do not switch until every client has been seeded or already exists.
  - Switching back to `SetClients` or `SetClientStore` later does not carry over clients registered or changed through dynamic client registration.
  - A removed client id leaves a tombstone and cannot be seeded again.

### Added

- `PushedAuthorizationRequestStore`, a PostgreSQL implementation of wicket's optional `storage.PushedAuthorizationRequestStore` port (PAR, RFC 9126), built with `store.NewPushedAuthorizationRequestStore(pool, logger)`. Writes are insert-only (an existing key fails with `storage.ErrDuplicateHandle`); `GetPushedAuthorizationRequest` reads without consuming; `TakePushedAuthorizationRequest` reads and deletes in a single statement, so of several concurrent takes of one key exactly one succeeds; `RemoveExpired` deletes records whose `RetentionExpiration` precedes the cutoff and returns the count. wicket never reclaims these records itself: a host that enables PAR must call `RemoveExpired` periodically (a cutoff of the current time is enough), or the table keeps growing. Neither read judges expiry. Once a take's delete has committed, a decode or transport error (any error other than `storage.ErrNotFound`) means the request may already be consumed. The store passes the wicket v0.8.0 `RunPushedAuthorizationRequestStoreSuite` (`SuiteVersion` 3.0.0) on PostgreSQL 15, and its `ConformsTo()` returns `3.0.0`.
- Migration `000005_pushed_authorization_requests`: the `pushed_authorization_requests` table and one index on `retention_expiration`. It creates a new table only, touches no existing table and needs no backfill; call `migrations.Up(ctx, pool)` to apply it. The visible `client_id` and time columns are for operator queries; the store reads every record from its payload. A build without `000005` has no down file for it, so its `migrations.Down` leaves `pushed_authorization_requests` behind and a later `Up` fails with "relation already exists": run `Down` with a build that includes `000005`, or drop the table by hand first.
- `ClientRegistrationStore`, a PostgreSQL implementation of wicket's `storage.ClientRegistrationStore` port (dynamic client registration) that also implements `storage.ClientOriginLookup` on the same value, built with `store.NewClientRegistrationStore(pool, logger)` and injected with `ServerConfig.SetClientRegistrationStore`. Once injected it serves every client read as well as CORS decisions, so it replaces `SetClientStore`, `SetClients` and `SetClientsProvider`; a host that does not enable dynamic client registration or a feature that depends on it does not need it. Clients are stored as the bytes of `storage.EncodeClient` and restored with `storage.DecodeClient`. `RegisterClient` is insert-only and returns revision 1; a client id that is registered, or was registered and removed, fails with `storage.ErrDuplicateHandle`. `UpdateClientRegistration` and `RemoveClientRegistration` succeed only when the stored revision equals the expected one (`storage.ErrVersionConflict` otherwise, `storage.ErrNotFound` for a missing or removed client id); each is a single conditional statement. Removal leaves a tombstone that keeps only the client id, revision and registration time, with no secret hash or registration access token digest. `FindClientsByAllowedOrigin` matches the origin exactly and does not filter on `Enabled`. Registered clients have no server-side lifecycle, so the store has no `RemoveExpired`. The store passes the wicket v0.8.0 `RunClientRegistrationStoreSuite` (`SuiteVersion` 3.0.0) on PostgreSQL 15, including both MAY cases, and its `ConformsTo()` returns `3.0.0`.
- Migration `000006_client_registrations`: the `client_registrations` table and a GIN index on `allowed_cors_origins` for the origin lookup. It creates a new table only, touches no existing table and needs no backfill; call `migrations.Up(ctx, pool)` to apply it. As with `000005`, a build without `000006` has no down file for it, so its `migrations.Down` leaves `client_registrations` behind and a later `Up` fails with "relation already exists": run `Down` with a build that includes `000006`, or drop the table by hand first.

## [0.2.1] - 2026-11-21

Documentation, migration comment and test corrections to 0.2.0. Schema, migration SQL statements and the Go API are unchanged; only comments in `000004_scoped_removal_columns.up.sql` were updated, and no new migration is needed. Hosts that upgraded from v0.1.x, including those already running 0.2.0, must still backfill their refresh tokens as described below if they have not yet called `RefreshTokenStore.RemoveExpired`.

### Fixed

- **Do not call `RefreshTokenStore.RemoveExpired` before backfilling legacy refresh tokens.** A wicket v0.1.x core never sets `CreationTime` or `Lifetime` on a refresh token, so this adapter derives `expires_at` as `0001-01-01` for every such token and the first `RemoveExpired` deletes all of them, including tokens that are still valid. The 0.2.0 upgrade notes recommended reclaiming expired records with each store's `RemoveExpired` before applying `000004`; that recommendation is withdrawn for refresh tokens, here, in section 6 of the deployment guide and in the comments of `000004_scoped_removal_columns.up.sql`. `RemoveExpired` on the authorization code, reference token and device code stores is unaffected and may still be used before the upgrade: wicket v0.1.x sets `CreationTime` and `Lifetime` on those records. Hosts that already followed the 0.2.0 advice and called `RefreshTokenStore.RemoveExpired` cannot recover the deleted tokens from the database: restore them from a backup, or let their holders authorize again. Hosts that stay on wicket v0.1.x with wicket-pg v0.1.3 must not call `RefreshTokenStore.RemoveExpired` either: it deletes every refresh token for the same reason.
- **Backfill legacy refresh tokens before their first reclamation.** Select them with `SELECT handle FROM refresh_tokens WHERE expires_at < '0002-01-01'` (a zero `CreationTime` plus a zero `Lifetime`), then for each handle call `GetRefreshToken`, set `CreationTime` and `Lifetime`, and call `UpdateRefreshToken` with the `Version` you read; the update recomputes `expires_at`. On `storage.ErrVersionConflict`, read the token again and retry. Before starting the v0.2.x writers, disable every automatic call the host makes to `RefreshTokenStore.RemoveExpired` (startup sequence, cron job, timer), and re-enable it only after the selection query returns no rows. For a client with no lifetime limit write `Lifetime = 2147483647` (the maximum), not 0: a zero `Lifetime` sets `expires_at` to the backfill time, so the next reclamation deletes the token and the selection query no longer finds it. Take the `Lifetime` value from the table in "既有 refresh token 记录的迁移" (migrating existing refresh token records) in wicket's storage persistence guide: https://github.com/gonewx/wicket/blob/v0.8.0/docs/storage-persistence-guide.md. The adapter provides no backfill helper because it cannot see each client's lifetime settings. The full recipe is in section 6.4 of the deployment guide (in Chinese): https://github.com/gonewx/wicket-pg/blob/v0.2.1/docs/deployment-guide.md
- **Refresh tokens written before the upgrade cannot be removed by session.** The 0.2.0 entry says records written before the upgrade can be removed by client or session. wicket v0.1.x never sets a refresh token's `SessionId`, so after the `000004` backfill those tokens have no `session_id` and `RemoveRefreshTokensBySession` does not select them; removal by client works. For the other tables the backfill takes the client and session that each payload carries.

The 0.2.0 entry in CHANGELOG.md is kept as published; the items above correct its maintenance window note and the last sentence of its `000004` item.

## [0.2.0] - 2026-11-21

This release targets wicket v0.8.0. Hosts that remain on wicket v0.1.x stay on wicket-pg v0.1.3.

### Upgrade notes

- **Stop old writers, run the NUL pre-check, then apply migration `000004` with `Up` before serving traffic.** Stop every writer still running a v0.1.x build, run the NUL pre-check, then call `migrations.Up(ctx, pool)` to apply `000004_scoped_removal_columns` before any v0.2.0 store serves traffic. A v0.1.x build writing after `000004` leaves the new columns `NULL` on insert and stale on update, and the backfill runs only once, inside the migration, so those rows would be silently missed by later removals by client or session. A payload holding an escaped NUL character (`\u0000`) makes `000004` fail and roll back as a whole. The upgrade steps, the pre-check queries and the rollback procedure are in section 6 (upgrading from v0.1.x) of the deployment guide, which is written in Chinese: https://github.com/gonewx/wicket-pg/blob/v0.2.0/docs/deployment-guide.md
- **Plan a maintenance window for large tables.** `000004` rewrites the authorization code, refresh token, reference token and device code tables and builds eight indexes in one transaction, holding locks throughout. Reclaiming expired records with each store's `RemoveExpired` first shortens it.
- **Do not use `migrations.Down` to back out `000004`.** It reverts every applied migration in reverse order, `000001` included, and drops all tables and data.
- **Rolling back only the binary has a cost.** A v0.1.3 build running on the `000004` schema writes rows whose new columns are `NULL` or stale. Upgrading to v0.2.0 again does not re-run the backfill, because `Up` sees `000004` as applied; redo `000004` by hand as described in section 6.3 of the deployment guide.
- **`ConformsTo()` returns `3.0.0`.** All nine stores report the `SuiteVersion` of the wicket v0.8.0 `storagetest`, `sessiontest` and `keymgmttest` suites, which is `3.0.0`; the value is taken from the suite constants. Compare each store's `ConformsTo()` with the matching suite constant rather than a hard-coded literal.
- **The refresh token security fixes of wicket v0.6.1 and v0.7.0 require this release.** Those fixes ship in wicket itself, and wicket-pg v0.1.x cannot be combined with any wicket release that carries them: a host using this adapter gets them only by upgrading to wicket v0.8.0 together with wicket-pg v0.2.0. Moving the host from wicket v0.1.x to v0.8.0 brings its own changes; read the wicket CHANGELOG before upgrading: https://github.com/gonewx/wicket/blob/v0.8.0/CHANGELOG.md
- **No pushed authorization request or client registration store yet.** wicket v0.8.0 defines the optional `storage.PushedAuthorizationRequestStore` and `storage.ClientRegistrationStore` ports; this release does not provide PostgreSQL implementations of them.

### Added

- `AuthorizationCodeStore.TakeAuthorizationCode`: reads and deletes an authorization code in a single statement. It does not check expiry, returns `storage.ErrNotFound` when the handle is absent, and of several concurrent takes of one code exactly one succeeds. Once the delete has committed, a decode or transport error (any error other than `storage.ErrNotFound`) means the code may already be consumed; a retry then fails with `storage.ErrNotFound`.
- Removal by client and by session, each returning the number of deleted records: `RemoveAuthorizationCodesByClient` / `RemoveAuthorizationCodesBySession`, `RemoveRefreshTokensByClient` / `RemoveRefreshTokensBySession`, `RemoveReferenceTokensByClient` / `RemoveReferenceTokensBySession`, `RemoveUserConsentsByClient` and `RemoveDeviceCodesBySession`. An empty client or session id returns `(0, nil)` without touching the database.
- Migration `000004_scoped_removal_columns`: visible `client_id` and `session_id` columns on the authorization code, refresh token and reference token tables and a visible `session_id` column on the device code table, one index on each of these seven columns and one on `user_consents.client_id`, and a backfill of existing rows from their payload, all in one transaction. Records written before the upgrade can therefore be removed by client or session as well.

### Changed

- Requires wicket v0.8.0 (v0.1.3 requires wicket v0.1.4). The go directive stays `go 1.27`.
- All nine stores pass the wicket v0.8.0 contract suites (`SuiteVersion` 3.0.0) on PostgreSQL 15.

## 0.1.x

Releases for the wicket v0.1.x line. Published tags are immutable, so these notes describe them as they are.

- **[0.1.3] - 2026-08-21**: the release to stay on when combined with wicket v0.1.x, and the first one whose go directive is `go 1.27` without a prerelease suffix.
- **0.1.1 and 0.1.2 - 2026-08-08**: usable, but they carry the prerelease go directive `go 1.27rc1`.
- **0.1.0 - 2026-08-08**: do not use. Fetched through the default Go module proxy it does not build, because the content served by the proxy and checksum database differs from the repository tag.

[Unreleased]: https://github.com/gonewx/wicket-pg/compare/v0.7.0...HEAD
[0.7.0]: https://github.com/gonewx/wicket-pg/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/gonewx/wicket-pg/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/gonewx/wicket-pg/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/gonewx/wicket-pg/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/gonewx/wicket-pg/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/gonewx/wicket-pg/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/gonewx/wicket-pg/compare/v0.1.3...v0.2.0
[0.1.3]: https://github.com/gonewx/wicket-pg/releases/tag/v0.1.3
