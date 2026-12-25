#!/bin/sh
# PostgreSQL image sources this during the first init only.
set -eu
psql -v ON_ERROR_STOP=1 -U postgres -d starry <<'SQL'
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
CREATE TABLE public.decision_daily (
  day date PRIMARY KEY, decisions bigint NOT NULL,
  successful bigint NOT NULL, mean_ms numeric NOT NULL
);
CREATE ROLE starry_reader LOGIN;
DO $$ BEGIN
  EXECUTE format('ALTER ROLE starry_reader PASSWORD %L', trim(pg_read_file('/run/secrets/reader')));
END $$;
ALTER ROLE starry_reader SET default_transaction_read_only = on;
GRANT CONNECT ON DATABASE starry TO starry_reader;
GRANT USAGE ON SCHEMA public TO starry_reader;
GRANT SELECT ON public.decision_daily TO starry_reader;
SQL
