-- 000008_hashed_bearer_handles.down.sql
-- Changes nothing: a digest cannot be turned back into its handle. The rows
-- stay, but builds that look handles up in plain form no longer find them,
-- so their holders must authorize again. Applying the up file once more is
-- safe, because it skips rows that already carry a digest.
SELECT 1;
