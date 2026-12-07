INSERT INTO products (sku, name, price, stock, is_active) VALUES
('SKU-001', 'Keyboard Mechanical K1', 450000, 25, TRUE),
('SKU-002', 'Mouse Wireless M2', 185000, 8, TRUE),
('SKU-003', 'Monitor 24 Inch IPS', 1750000, 15, TRUE),
('SKU-004', 'Kabel HDMI 2M (Lama)', 45000, 0, FALSE),
('SKU-005', 'USB-C Hub 6-in-1', 275000, 6, TRUE),
('SKU-006', 'Laptop Stand Aluminium', 220000, 30, TRUE),
('SKU-007', 'Webcam 1080p HD', 390000, 12, TRUE),
('SKU-008', 'Headset Bluetooth H5', 520000, 4, TRUE),
('SKU-009', 'Mousepad XL Deskmat', 95000, 40, TRUE),
('SKU-010', 'SSD External 500GB', 890000, 9, TRUE),
('SKU-011', 'Router Wi-Fi 6 AX1800', 780000, 18, TRUE),
('SKU-012', 'Flashdisk 64GB USB 3.0', 85000, 55, TRUE),
('SKU-013', 'Tripod Meja Mini', 65000, 0, TRUE),
('SKU-014', 'Charger GaN 65W', 320000, 20, TRUE);

INSERT INTO stock_movements (product_id, type, qty, note) VALUES
(1, 'in', 25, 'Initial stock'),
(2, 'in', 10, 'Initial stock'),
(2, 'out', 2, 'Order #1'),
(5, 'in', 8, 'Initial stock'),
(5, 'out', 2, 'Order #2'),
(7, 'in', 13, 'Initial stock'),
(7, 'out', 1, 'Order #2');

INSERT INTO sales_orders (customer, status, total) VALUES
('Toko Maju Jaya', 'CREATED', 370000),
('CV Sinar Abadi', 'CREATED', 940000);

INSERT INTO sales_order_items (order_id, sku, qty, unit_price) VALUES
(1, 'SKU-002', 2, 185000),
(2, 'SKU-005', 2, 275000),
(2, 'SKU-007', 1, 390000);