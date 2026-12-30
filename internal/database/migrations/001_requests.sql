CREATE SEQUENCE maka.request_numbers;

CREATE TABLE maka.pickup_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    request_number text NOT NULL UNIQUE,
    request_type text NOT NULL CHECK (request_type IN ('Pickup', 'Delivery')),
    po_number text NOT NULL,
    part_name text NOT NULL,
    quantity integer NOT NULL CHECK (quantity > 0),
    dimensi_part text NOT NULL,
    weight numeric NOT NULL CHECK (weight >= 0),
    total_cbm numeric NOT NULL CHECK (total_cbm >= 0),
    pickup_address text NOT NULL,
    destination_address text NOT NULL,
    supplier_name text NOT NULL,
    requester_name text NOT NULL,
    shipping_options text NOT NULL CHECK (shipping_options IN ('Air', 'Ocean')),
    shipment_status text NOT NULL DEFAULT 'Waiting'
        CHECK (shipment_status IN ('Waiting', 'On process', 'On delivery', 'Has arrived', 'Finished')),
    pickup_date date NOT NULL,
    request_date timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX pickup_newest ON maka.pickup_requests (request_date DESC, id DESC);
CREATE INDEX pickup_by_status ON maka.pickup_requests (shipment_status, request_date DESC);

CREATE TABLE maka.request_documents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id uuid NOT NULL REFERENCES maka.pickup_requests(id) ON DELETE CASCADE,
    position integer NOT NULL,
    filename text NOT NULL,
    content bytea NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 10485760),
    UNIQUE (request_id, position)
);

-- Keep binary data out of listings and XLSX exports.
CREATE VIEW maka.request_list AS
SELECT r.id, r.request_number, r.request_type, r.po_number, r.part_name,
       r.quantity, r.dimensi_part, r.weight, r.total_cbm, r.pickup_address,
       r.destination_address, r.supplier_name, r.requester_name,
       r.shipping_options, r.shipment_status, r.pickup_date, r.request_date,
       COALESCE((SELECT string_agg(d.filename, ' · ' ORDER BY d.position)
                 FROM maka.request_documents d WHERE d.request_id = r.id), '') AS import_documents
FROM maka.pickup_requests r;
