-- SPDX-License-Identifier: GPL-3.0-or-later
-- Two names an unescaped GRANT ON sso_a_b.* would both match; temporary users must only reach the first.

DROP DATABASE IF EXISTS sso_a_b;
CREATE DATABASE sso_a_b;
CREATE TABLE sso_a_b.notes (id INT PRIMARY KEY, body VARCHAR(50));
INSERT INTO sso_a_b.notes VALUES (1, 'in scope');

DROP DATABASE IF EXISTS sso_axb;
CREATE DATABASE sso_axb;
CREATE TABLE sso_axb.secrets (id INT PRIMARY KEY, body VARCHAR(50));
INSERT INTO sso_axb.secrets VALUES (1, 'out of scope');
