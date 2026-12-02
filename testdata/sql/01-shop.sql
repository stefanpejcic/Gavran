-- SPDX-License-Identifier: GPL-3.0-or-later
-- A small ordinary shop: foreign keys, a composite key, a view and a trigger.

DROP DATABASE IF EXISTS shop;
CREATE DATABASE shop CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE shop;

CREATE TABLE customers (
  id INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  email VARCHAR(190) NOT NULL UNIQUE,
  name VARCHAR(100) NOT NULL,
  city VARCHAR(100) NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB;

CREATE TABLE products (
  id INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  sku VARCHAR(32) NOT NULL,
  title VARCHAR(200) NOT NULL,
  price DECIMAL(10,2) NOT NULL,
  stock INT NOT NULL DEFAULT 0,
  UNIQUE KEY uq_sku (sku),
  KEY idx_title (title)
) ENGINE=InnoDB;

CREATE TABLE orders (
  id INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  customer_id INT UNSIGNED NOT NULL,
  status ENUM('new','paid','shipped','cancelled') NOT NULL DEFAULT 'new',
  placed_at DATETIME NOT NULL,
  note TEXT NULL,
  CONSTRAINT fk_orders_customer FOREIGN KEY (customer_id) REFERENCES customers (id) ON DELETE RESTRICT
) ENGINE=InnoDB;

CREATE TABLE order_items (
  order_id INT UNSIGNED NOT NULL,
  product_id INT UNSIGNED NOT NULL,
  quantity SMALLINT UNSIGNED NOT NULL DEFAULT 1,
  unit_price DECIMAL(10,2) NOT NULL,
  PRIMARY KEY (order_id, product_id),
  CONSTRAINT fk_items_order FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE CASCADE,
  CONSTRAINT fk_items_product FOREIGN KEY (product_id) REFERENCES products (id)
) ENGINE=InnoDB;

CREATE TABLE audit_log (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  message VARCHAR(255) NOT NULL,
  logged_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB;

INSERT INTO customers (email, name, city, created_at) VALUES
  ('ana@example.com', 'Ana Petrović', 'Beograd', '2025-01-03 10:00:00'),
  ('marko@example.com', 'Marko Jovanović', 'Novi Sad', '2025-01-04 11:30:00'),
  ('jelena@example.com', 'Jelena Đorđević', 'Niš', '2025-02-10 09:15:00'),
  ('john@example.com', 'John Smith', NULL, '2025-03-01 16:45:00'),
  ('zoe@example.com', 'Zoë Müller', 'Zürich', '2025-03-02 08:00:00');

INSERT INTO products (sku, title, price, stock) VALUES
  ('KB-01', 'Mechanical keyboard', 89.90, 12),
  ('MS-02', 'Wireless mouse', 24.50, 40),
  ('MN-27', '27" monitor', 279.00, 5),
  ('CB-USB', 'USB-C cable', 7.99, 200),
  ('HD-1T', 'External drive 1 TB', 59.00, 0);

INSERT INTO orders (customer_id, status, placed_at, note) VALUES
  (1, 'paid', '2025-04-01 12:00:00', NULL),
  (1, 'shipped', '2025-04-15 14:20:00', 'Leave at the door'),
  (2, 'new', '2025-05-02 09:00:00', NULL),
  (3, 'cancelled', '2025-05-03 18:30:00', 'Changed mind'),
  (5, 'paid', '2025-05-10 07:45:00', NULL);

INSERT INTO order_items (order_id, product_id, quantity, unit_price) VALUES
  (1, 1, 1, 89.90), (1, 4, 2, 7.99),
  (2, 3, 1, 279.00),
  (3, 2, 1, 24.50), (3, 4, 3, 7.99),
  (4, 5, 1, 59.00),
  (5, 1, 1, 89.90), (5, 2, 1, 24.50);

CREATE VIEW order_totals AS
  SELECT o.id AS order_id, c.name AS customer, SUM(i.quantity * i.unit_price) AS total
  FROM orders o JOIN customers c ON c.id = o.customer_id JOIN order_items i ON i.order_id = o.id
  GROUP BY o.id, c.name;

CREATE TRIGGER trg_orders_status AFTER UPDATE ON orders FOR EACH ROW
  INSERT INTO audit_log (message) VALUES (CONCAT('order ', NEW.id, ' is now ', NEW.status));
