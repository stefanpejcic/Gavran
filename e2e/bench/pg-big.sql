-- SPDX-License-Identifier: GPL-3.0-or-later
-- The PostgreSQL benchmark table: alice_perf.public.big with 10,000,000 rows (about 1 GB), the same shape as the MySQL one.
-- Run as the postgres role on postgres17 of the e2e stack: psql -U postgres -f bench/pg-big.sql
DROP DATABASE IF EXISTS alice_perf;
CREATE DATABASE alice_perf OWNER alice;
\connect alice_perf alice
CREATE TABLE big (id serial PRIMARY KEY, n integer NOT NULL, label varchar(40) NOT NULL, pad char(60) NOT NULL, created timestamp NOT NULL);
INSERT INTO big (n, label, pad, created)
  SELECT i + 1, 'row ' || i, repeat('x', 60), timestamp '2025-01-01' + i * interval '1 second' FROM generate_series(1, 10000000) AS i;
VACUUM ANALYZE big;
