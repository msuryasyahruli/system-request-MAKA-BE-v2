-- Optional local demo only. Re-running this never resets any existing stock.
INSERT INTO maka.suppliers (name) VALUES
    ('PT Astra Otoparts'),
    ('Gajah Tunggal'),
    ('Aisin Asia'),
    ('Yuasa Battery'),
    ('Showa Indonesia'),
    ('NGK Busi'),
    ('Federal Parts'),
    ('Aspira Premier'),
    ('NSK Indonesia'),
    ('Stanley Electric'),
    ('Nissin Brake'),
    ('Denso Indonesia'),
    ('Bando Indonesia'),
    ('Mitsuba Indonesia')
ON CONFLICT DO NOTHING;

INSERT INTO maka.parts (code, name, supplier, stock, price) VALUES
    ('SP-001', 'Filter Oli', 'PT Astra Otoparts', 85, 45000),
    ('SP-002', 'Ban Tubeless', 'Gajah Tunggal', 16, 315000),
    ('SP-003', 'Kampas Rem', 'Aisin Asia', 120, 68000),
    ('SP-004', 'Aki 12V', 'Yuasa Battery', 12, 285000),
    ('SP-005', 'Shockbreaker', 'Showa Indonesia', 24, 425000),
    ('SP-006', 'Busi Standar', 'NGK Busi', 210, 28000),
    ('SP-007', 'Rantai Motor', 'Federal Parts', 18, 135000),
    ('SP-008', 'Kabel Kopling', 'Aspira Premier', 62, 54000),
    ('SP-009', 'Bearing Roda', 'NSK Indonesia', 96, 38000),
    ('SP-010', 'Filter Udara', 'PT Astra Otoparts', 14, 62000),
    ('SP-011', 'Lampu LED', 'Stanley Electric', 45, 158000),
    ('SP-012', 'Piringan Cakram', 'Nissin Brake', 8, 240000),
    ('SP-013', 'Seal Fork', 'Showa Indonesia', 116, 32000),
    ('SP-014', 'Busi Iridium', 'Denso Indonesia', 140, 85000),
    ('SP-015', 'V-Belt', 'Bando Indonesia', 32, 142000),
    ('SP-016', 'Kabel Gas', 'Federal Parts', 19, 42000),
    ('SP-017', 'Saklar Rem', 'Mitsuba Indonesia', 73, 36000),
    ('SP-018', 'Klakson', 'Denso Indonesia', 10, 95000)
ON CONFLICT DO NOTHING;
