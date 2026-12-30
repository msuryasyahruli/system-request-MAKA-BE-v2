CREATE SEQUENCE maka.po_numbers START 1001;
CREATE SEQUENCE maka.gr_numbers START 3001;
CREATE SEQUENCE maka.do_numbers START 4001;

CREATE TABLE maka.documents (
    number text PRIMARY KEY,
    kind text NOT NULL,
    document_date date NOT NULL,
    status text NOT NULL,
    supplier text REFERENCES maka.suppliers(name),
    estimated_date date,
    warehouse text NOT NULL DEFAULT '',
    method text NOT NULL DEFAULT '',
    reference text REFERENCES maka.documents(number),
    delivery_note text NOT NULL DEFAULT '',
    destination text NOT NULL DEFAULT '',
    address text NOT NULL DEFAULT '',
    courier text NOT NULL DEFAULT '',
    tracking text NOT NULL DEFAULT '',
    notes text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (
        (kind = 'orders' AND supplier IS NOT NULL AND reference IS NULL
         AND estimated_date IS NOT NULL AND estimated_date >= document_date
         AND status IN ('Menunggu','Diproses','Selesai','Dibatalkan')) OR
        (kind = 'receiving' AND supplier IS NOT NULL AND reference IS NOT NULL
         AND status IN ('Menunggu','Dicek','Diterima','Tidak Sesuai')) OR
        (kind = 'shipping' AND supplier IS NULL AND reference IS NULL
         AND status IN ('Siap Kirim','Perjalanan','Terkirim','Tertunda'))
    )
);

CREATE INDEX document_newest ON maka.documents(kind, created_at DESC);
CREATE INDEX document_status ON maka.documents(kind, status, document_date);
CREATE UNIQUE INDEX one_complete_receipt ON maka.documents(reference) WHERE status='Diterima';

CREATE TABLE maka.document_items (
    number text NOT NULL REFERENCES maka.documents(number),
    position integer NOT NULL,
    part_code text NOT NULL REFERENCES maka.parts(code),
    quantity integer NOT NULL CHECK (quantity >= 0),
    unit_price bigint NOT NULL DEFAULT 0 CHECK (unit_price >= 0),
    ordered_quantity bigint NOT NULL DEFAULT 0 CHECK (ordered_quantity >= 0),
    condition text NOT NULL DEFAULT '',
    rack text NOT NULL DEFAULT '',
    weight numeric NOT NULL DEFAULT 0 CHECK (weight >= 0),
    remarks text NOT NULL DEFAULT '',
    PRIMARY KEY (number, position)
);

CREATE INDEX document_items_by_part ON maka.document_items(part_code);

CREATE VIEW maka.warehouse_list AS
SELECT d.kind, d.number, d.document_date AS date, d.status, d.created_at AS "createdAt",
       d.supplier, d.reference, d.destination, d.courier, d.tracking,
       i.quantity, i.total
FROM maka.documents d
JOIN LATERAL (
    SELECT sum(quantity) AS quantity, sum(quantity::numeric * unit_price) AS total
    FROM maka.document_items WHERE number = d.number
) i ON true;

CREATE VIEW maka.warehouse_detail AS
SELECT l.*, jsonb_build_object(
    'number', d.number, 'date', d.document_date, 'supplier', coalesce(d.supplier, ''),
    'estimatedDate', coalesce(to_char(d.estimated_date,'YYYY-MM-DD'), ''),
    'warehouse', d.warehouse, 'method', d.method, 'reference', coalesce(d.reference,''),
    'deliveryNote', d.delivery_note, 'destination', d.destination, 'address', d.address,
    'courier', d.courier, 'tracking', d.tracking, 'notes', d.notes,
    'items', (SELECT jsonb_agg(jsonb_build_object(
                 'partCode', i.part_code, 'name', p.name, 'quantity', i.quantity,
                 'unitPrice', i.unit_price, 'orderedQuantity', i.ordered_quantity,
                 'condition', i.condition, 'rack', i.rack, 'weight', i.weight, 'remarks', i.remarks
             ) ORDER BY i.position)
             FROM maka.document_items i JOIN maka.parts p ON p.code=i.part_code
             WHERE i.number=d.number)
) AS values
FROM maka.warehouse_list l JOIN maka.documents d ON d.number=l.number;
