CREATE TABLE maka.suppliers (
    name text PRIMARY KEY CHECK (btrim(name) <> '')
);

CREATE TABLE maka.parts (
    code text PRIMARY KEY,
    name text NOT NULL,
    supplier text NOT NULL REFERENCES maka.suppliers(name),
    price bigint NOT NULL CHECK (price >= 0 AND price <= 9007199254740991),
    stock bigint NOT NULL DEFAULT 0 CHECK (stock >= 0 AND stock <= 9007199254740991),
    min_stock integer NOT NULL DEFAULT 20 CHECK (min_stock >= 0)
);

CREATE INDEX parts_by_supplier ON maka.parts(supplier);
