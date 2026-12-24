-- 000008_hashed_bearer_handles.up.sql
-- Replaces every stored bearer handle with its digest, so that reading the
-- database or a backup yields no value that can be redeemed:
--
--   handle = 'sha256:' || hex(SHA-256(UTF-8 bytes of the handle))
--
-- The stores compute the same value from the handle they are given. Rows
-- that already carry the prefix are left alone. device_codes.user_code is
-- not converted: it is short enough to be guessed from its digest and does
-- not redeem anything by itself.
UPDATE authorization_codes
SET handle = 'sha256:' || encode(sha256(convert_to(handle, 'UTF8')), 'hex')
WHERE handle NOT LIKE 'sha256:%';

UPDATE refresh_tokens
SET handle = 'sha256:' || encode(sha256(convert_to(handle, 'UTF8')), 'hex')
WHERE handle NOT LIKE 'sha256:%';

UPDATE reference_tokens
SET handle = 'sha256:' || encode(sha256(convert_to(handle, 'UTF8')), 'hex')
WHERE handle NOT LIKE 'sha256:%';

UPDATE device_codes
SET handle = 'sha256:' || encode(sha256(convert_to(handle, 'UTF8')), 'hex')
WHERE handle NOT LIKE 'sha256:%';

UPDATE backchannel_auth_requests
SET handle = 'sha256:' || encode(sha256(convert_to(handle, 'UTF8')), 'hex')
WHERE handle NOT LIKE 'sha256:%';
