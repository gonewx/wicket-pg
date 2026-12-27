-- 000008_subject_columns.down.sql
-- Drops the columns and indexes added by 000008. The payload is untouched,
-- so a later Up fills the columns again.
DROP INDEX IF EXISTS idx_backchannel_auth_requests_subject_client;
DROP INDEX IF EXISTS idx_device_codes_subject_client;
DROP INDEX IF EXISTS idx_reference_tokens_subject_client;
DROP INDEX IF EXISTS idx_refresh_tokens_subject_client;
DROP INDEX IF EXISTS idx_authorization_codes_subject_client;
ALTER TABLE backchannel_auth_requests DROP COLUMN IF EXISTS client_id;
ALTER TABLE backchannel_auth_requests DROP COLUMN IF EXISTS subject_id;
ALTER TABLE device_codes DROP COLUMN IF EXISTS client_id;
ALTER TABLE device_codes DROP COLUMN IF EXISTS subject_id;
ALTER TABLE reference_tokens DROP COLUMN IF EXISTS subject_id;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS subject_id;
ALTER TABLE authorization_codes DROP COLUMN IF EXISTS subject_id;
