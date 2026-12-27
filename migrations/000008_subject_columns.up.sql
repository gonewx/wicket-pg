-- 000008_subject_columns.up.sql
-- Contract suite 7.0.0 support (wicket v0.18.0): removal by subject.
--
--   * subject_id holds the subject the ports match on: the first sub claim
--     of the record's principal, or of the claims of a reference token. It is
--     NULL when there is none or its value is not a string. For a CIBA
--     request it is not the SubjectId field, which usually holds a login hint.
--   * device_codes and backchannel_auth_requests also get client_id, the
--     second condition of the removals by subject and client.
--   * Existing rows are backfilled from the payload in this transaction. A row
--     without subject_id is never removed by subject and no error reports it,
--     so stop writers of earlier versions before applying this file.
--
-- jsonb rejects the NUL escape the codec can write into any string field, so
-- it is cut out of the text before the cast; one behind an escaped backslash
-- is ordinary text and stays. Comparison is byte by byte under every
-- deterministic collation, which a database default always is. The index also
-- serves subject_id alone.
ALTER TABLE authorization_codes ADD COLUMN subject_id text;
ALTER TABLE refresh_tokens ADD COLUMN subject_id text;
ALTER TABLE reference_tokens ADD COLUMN subject_id text;
ALTER TABLE device_codes ADD COLUMN subject_id text;
ALTER TABLE device_codes ADD COLUMN client_id text;
ALTER TABLE backchannel_auth_requests ADD COLUMN subject_id text;
ALTER TABLE backchannel_auth_requests ADD COLUMN client_id text;

UPDATE authorization_codes SET
    subject_id = (SELECT CASE WHEN jsonb_typeof(c.v->'Value') = 'string' THEN NULLIF(c.v->>'Value', '') END
                  FROM jsonb_array_elements(CASE WHEN jsonb_typeof(d.m->'Subject'->'Identities') = 'array' THEN d.m->'Subject'->'Identities' ELSE '[]'::jsonb END) WITH ORDINALITY AS i(v, n),
                       jsonb_array_elements(CASE WHEN jsonb_typeof(i.v->'claims') = 'array' THEN i.v->'claims' ELSE '[]'::jsonb END) WITH ORDINALITY AS c(v, n)
                  WHERE c.v->>'Type' = 'sub'
                  ORDER BY i.n, c.n
                  LIMIT 1)
FROM (SELECT h, (CASE WHEN strpos(txt, '\u0000') > 0
                         THEN regexp_replace(txt, '(?<!\\)((?:\\\\)*)\\u0000', '\1', 'g')
                         ELSE txt END)::jsonb AS m
      FROM (SELECT handle AS h,
                   convert_from(decode(payload->>'payload', 'base64'), 'UTF8') AS txt
            FROM authorization_codes) raw) d
WHERE authorization_codes.handle = d.h;

UPDATE refresh_tokens SET
    subject_id = (SELECT CASE WHEN jsonb_typeof(c.v->'Value') = 'string' THEN NULLIF(c.v->>'Value', '') END
                  FROM jsonb_array_elements(CASE WHEN jsonb_typeof(d.m->'Subject'->'Identities') = 'array' THEN d.m->'Subject'->'Identities' ELSE '[]'::jsonb END) WITH ORDINALITY AS i(v, n),
                       jsonb_array_elements(CASE WHEN jsonb_typeof(i.v->'claims') = 'array' THEN i.v->'claims' ELSE '[]'::jsonb END) WITH ORDINALITY AS c(v, n)
                  WHERE c.v->>'Type' = 'sub'
                  ORDER BY i.n, c.n
                  LIMIT 1)
FROM (SELECT h, (CASE WHEN strpos(txt, '\u0000') > 0
                         THEN regexp_replace(txt, '(?<!\\)((?:\\\\)*)\\u0000', '\1', 'g')
                         ELSE txt END)::jsonb AS m
      FROM (SELECT handle AS h,
                   convert_from(decode(payload->>'payload', 'base64'), 'UTF8') AS txt
            FROM refresh_tokens) raw) d
WHERE refresh_tokens.handle = d.h;

UPDATE reference_tokens SET
    subject_id = (SELECT CASE WHEN jsonb_typeof(c.v->'Value') = 'string' THEN NULLIF(c.v->>'Value', '') END
                  FROM jsonb_array_elements(CASE WHEN jsonb_typeof(d.m->'Claims') = 'array' THEN d.m->'Claims' ELSE '[]'::jsonb END) WITH ORDINALITY AS c(v, n)
                  WHERE c.v->>'Type' = 'sub'
                  ORDER BY c.n
                  LIMIT 1)
FROM (SELECT h, (CASE WHEN strpos(txt, '\u0000') > 0
                         THEN regexp_replace(txt, '(?<!\\)((?:\\\\)*)\\u0000', '\1', 'g')
                         ELSE txt END)::jsonb AS m
      FROM (SELECT handle AS h,
                   convert_from(decode(payload->>'payload', 'base64'), 'UTF8') AS txt
            FROM reference_tokens) raw) d
WHERE reference_tokens.handle = d.h;

UPDATE device_codes SET
    client_id = NULLIF(d.m->>'ClientId', ''),
    subject_id = (SELECT CASE WHEN jsonb_typeof(c.v->'Value') = 'string' THEN NULLIF(c.v->>'Value', '') END
                  FROM jsonb_array_elements(CASE WHEN jsonb_typeof(d.m->'Subject'->'Identities') = 'array' THEN d.m->'Subject'->'Identities' ELSE '[]'::jsonb END) WITH ORDINALITY AS i(v, n),
                       jsonb_array_elements(CASE WHEN jsonb_typeof(i.v->'claims') = 'array' THEN i.v->'claims' ELSE '[]'::jsonb END) WITH ORDINALITY AS c(v, n)
                  WHERE c.v->>'Type' = 'sub'
                  ORDER BY i.n, c.n
                  LIMIT 1)
FROM (SELECT h, (CASE WHEN strpos(txt, '\u0000') > 0
                         THEN regexp_replace(txt, '(?<!\\)((?:\\\\)*)\\u0000', '\1', 'g')
                         ELSE txt END)::jsonb AS m
      FROM (SELECT handle AS h,
                   convert_from(decode(payload->>'payload', 'base64'), 'UTF8') AS txt
            FROM device_codes) raw) d
WHERE device_codes.handle = d.h;

UPDATE backchannel_auth_requests SET
    client_id = NULLIF(d.m->>'ClientId', ''),
    subject_id = (SELECT CASE WHEN jsonb_typeof(c.v->'Value') = 'string' THEN NULLIF(c.v->>'Value', '') END
                  FROM jsonb_array_elements(CASE WHEN jsonb_typeof(d.m->'Subject'->'Identities') = 'array' THEN d.m->'Subject'->'Identities' ELSE '[]'::jsonb END) WITH ORDINALITY AS i(v, n),
                       jsonb_array_elements(CASE WHEN jsonb_typeof(i.v->'claims') = 'array' THEN i.v->'claims' ELSE '[]'::jsonb END) WITH ORDINALITY AS c(v, n)
                  WHERE c.v->>'Type' = 'sub'
                  ORDER BY i.n, c.n
                  LIMIT 1)
FROM (SELECT h, (CASE WHEN strpos(txt, '\u0000') > 0
                         THEN regexp_replace(txt, '(?<!\\)((?:\\\\)*)\\u0000', '\1', 'g')
                         ELSE txt END)::jsonb AS m
      FROM (SELECT handle AS h,
                   convert_from(decode(payload->>'payload', 'base64'), 'UTF8') AS txt
            FROM backchannel_auth_requests) raw) d
WHERE backchannel_auth_requests.handle = d.h;

CREATE INDEX idx_authorization_codes_subject_client ON authorization_codes (subject_id, client_id);
CREATE INDEX idx_refresh_tokens_subject_client ON refresh_tokens (subject_id, client_id);
CREATE INDEX idx_reference_tokens_subject_client ON reference_tokens (subject_id, client_id);
CREATE INDEX idx_device_codes_subject_client ON device_codes (subject_id, client_id);
CREATE INDEX idx_backchannel_auth_requests_subject_client ON backchannel_auth_requests (subject_id, client_id);
