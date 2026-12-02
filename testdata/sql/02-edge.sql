-- SPDX-License-Identifier: GPL-3.0-or-later
-- Ugly real-world cases; add a table here for every bug about data or names.

DROP DATABASE IF EXISTS edge_cases;
CREATE DATABASE edge_cases CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE edge_cases;

-- zero dates are only accepted without the strict date modes
SET SESSION sql_mode = '';

CREATE TABLE emoji (
  id INT PRIMARY KEY,
  body VARCHAR(100) NOT NULL
) CHARACTER SET utf8mb4;
INSERT INTO emoji VALUES (1, 'raven 🐦‍⬛ and pigeon 🕊️'), (2, '👩🏽‍💻 family 👨‍👩‍👧‍👦'), (3, 'right-to-left مرحبا');

CREATE TABLE legacy_latin1 (
  id INT PRIMARY KEY,
  name VARCHAR(50)
) CHARACTER SET latin1;
INSERT INTO legacy_latin1 VALUES (1, 'café'), (2, 'naïve façade');

CREATE TABLE legacy_cp1250 (
  id INT PRIMARY KEY,
  name VARCHAR(50)
) CHARACTER SET cp1250;
INSERT INTO legacy_cp1250 VALUES (1, 'Čačak'), (2, 'Šabac'), (3, 'Žabalj'), (4, 'Đakovica');

CREATE TABLE `select` (
  `from` INT PRIMARY KEY,
  `where` VARCHAR(20),
  `order` INT
);
INSERT INTO `select` VALUES (1, 'reserved', 2);

CREATE TABLE `back``tick table` (
  `id` INT PRIMARY KEY,
  `col``with``ticks` VARCHAR(20),
  `has space` VARCHAR(20),
  `dot.name` VARCHAR(20)
);
INSERT INTO `back``tick table` VALUES (1, 'ticks', 'space', 'dot');

CREATE TABLE `ćirilica_ћирилица` (
  `ид` INT PRIMARY KEY,
  `назив` VARCHAR(50),
  `größe` INT
);
INSERT INTO `ćirilica_ћирилица` VALUES (1, 'Гавран', 42);

CREATE TABLE zero_dates (
  id INT PRIMARY KEY,
  d DATE,
  dt DATETIME,
  t TIME,
  y YEAR
);
INSERT INTO zero_dates VALUES (1, '0000-00-00', '0000-00-00 00:00:00', '-838:59:59', 0000), (2, '2025-02-00', '1000-01-01 00:00:00', '838:59:59', 2155);

CREATE TABLE numbers (
  id INT PRIMARY KEY,
  big_unsigned BIGINT UNSIGNED,
  big_signed BIGINT,
  dec_max DECIMAL(65,30),
  f FLOAT,
  d DOUBLE,
  tiny TINYINT(1),
  b BIT(10)
);
INSERT INTO numbers VALUES
  (1, 18446744073709551615, -9223372036854775808, 99999999999999999999999999999999999.999999999999999999999999999999, 3.14159, 1e308, 1, b'1010101010'),
  (2, 9007199254740993, 9223372036854775807, -0.000000000000000000000000000001, -0, -2.2250738585072014e-308, 0, b'0'),
  (3, NULL, NULL, NULL, NULL, NULL, NULL, NULL);

CREATE TABLE json_docs (
  id INT PRIMARY KEY,
  doc JSON
);
INSERT INTO json_docs VALUES (1, '{"name": "Gavran", "tags": ["db", "go"], "nested": {"n": 1}}'), (2, '[1, 2, 3]'), (3, 'null'), (4, NULL);

CREATE TABLE generated_cols (
  id INT PRIMARY KEY,
  price DECIMAL(10,2) NOT NULL,
  qty INT NOT NULL,
  total DECIMAL(12,2) GENERATED ALWAYS AS (price * qty) STORED,
  label VARCHAR(40) GENERATED ALWAYS AS (CONCAT('x', qty)) VIRTUAL
);
INSERT INTO generated_cols (id, price, qty) VALUES (1, 2.50, 4), (2, 10.00, 1);

CREATE TABLE enums_sets (
  id INT PRIMARY KEY,
  size ENUM('small', 'medium', 'large', 'it''s quoted'),
  flags SET('a', 'b', 'c', 'with space?')
);
INSERT INTO enums_sets VALUES (1, 'medium', 'a,c'), (2, 'it''s quoted', ''), (3, NULL, NULL);

CREATE TABLE geo (
  id INT PRIMARY KEY,
  location POINT NOT NULL,
  area POLYGON NULL
);
INSERT INTO geo VALUES (1, ST_GeomFromText('POINT(20.46 44.81)'), ST_GeomFromText('POLYGON((0 0, 1 0, 1 1, 0 1, 0 0))'));

CREATE TABLE blobs (
  id INT PRIMARY KEY,
  small_bin BINARY(4),
  var_bin VARBINARY(16),
  data MEDIUMBLOB,
  uuid_bin BINARY(16)
);
INSERT INTO blobs VALUES
  (1, 0x00FF10AB, 0xDEADBEEF, 0x89504E470D0A1A0A0000000D49484452, UNHEX(REPLACE('3f06af63-a93c-11e4-9797-00505690773f', '-', ''))),
  (2, NULL, '', REPEAT(0x00, 70000), NULL);

CREATE TABLE no_primary_key (
  a INT,
  b VARCHAR(20)
);
INSERT INTO no_primary_key VALUES (1, 'dup'), (1, 'dup'), (2, NULL);

CREATE TABLE unique_not_null (
  code VARCHAR(10) NOT NULL,
  label VARCHAR(20),
  UNIQUE KEY uq_code (code)
);
INSERT INTO unique_not_null VALUES ('A', 'first'), ('B', 'second');

CREATE TABLE composite_key (
  tenant INT NOT NULL,
  item VARCHAR(20) NOT NULL,
  qty INT,
  PRIMARY KEY (tenant, item)
);
INSERT INTO composite_key VALUES (1, 'x', 5), (1, 'y', 6), (2, 'x', 7);

CREATE TABLE xss (
  id INT PRIMARY KEY,
  `<img src=x onerror=alert(1)>` VARCHAR(100),
  payload TEXT
);
INSERT INTO xss VALUES
  (1, '<script>alert(1)</script>', '"><svg onload=alert(2)>'),
  (2, '{{constructor.constructor(''alert(3)'')()}}', 'javascript:alert(4)');

CREATE TABLE `<script>alert('table')</script>` (
  id INT PRIMARY KEY
);
