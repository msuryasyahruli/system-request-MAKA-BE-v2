ALTER TABLE maka.parts
    ADD COLUMN category text NOT NULL DEFAULT 'Lainnya'
    CHECK (length(btrim(category)) BETWEEN 1 AND 100);
