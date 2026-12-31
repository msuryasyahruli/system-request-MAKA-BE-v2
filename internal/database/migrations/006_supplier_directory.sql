-- Existing suppliers and quick creation from the catalog have no manually entered code.
CREATE SEQUENCE maka.supplier_numbers;
ALTER TABLE maka.suppliers
    ADD COLUMN code text NOT NULL UNIQUE DEFAULT ('SUP-AUTO-' || nextval('maka.supplier_numbers')),
    ADD COLUMN email text NOT NULL DEFAULT '',
    ADD COLUMN phone text NOT NULL DEFAULT '',
    ADD COLUMN address text NOT NULL DEFAULT '',
    ADD COLUMN status text NOT NULL DEFAULT 'Aktif' CHECK (status IN ('Aktif', 'Nonaktif'));

ALTER SEQUENCE maka.supplier_numbers OWNED BY maka.suppliers.code;

-- Keep the current name-based references valid when a supplier is renamed.
ALTER TABLE maka.parts
    DROP CONSTRAINT parts_supplier_fkey,
    ADD CONSTRAINT parts_supplier_fkey FOREIGN KEY (supplier) REFERENCES maka.suppliers(name) ON UPDATE CASCADE;
ALTER TABLE maka.documents
    DROP CONSTRAINT documents_supplier_fkey,
    ADD CONSTRAINT documents_supplier_fkey FOREIGN KEY (supplier) REFERENCES maka.suppliers(name) ON UPDATE CASCADE;
CREATE INDEX documents_by_supplier ON maka.documents(supplier);
