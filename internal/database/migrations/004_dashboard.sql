-- The dashboard follows inbound purchase orders, not outbound delivery notes.
CREATE VIEW maka.order_overview AS
SELECT d.number AS id, d.number AS kode, d.document_date AS tanggal, d.supplier,
       items.names AS sparepart, items.qty, 'pcs'::text AS unit,
       CASE d.status
         WHEN 'Menunggu' THEN 'Dipesan'
         WHEN 'Diproses' THEN 'Dikirim'
         WHEN 'Selesai' THEN 'Diterima'
         ELSE 'Dibatalkan'
       END AS status, d.created_at AS "createdAt"
FROM maka.documents d
JOIN LATERAL (
    SELECT string_agg(p.name, ', ' ORDER BY i.position) AS names, sum(i.quantity) AS qty
    FROM maka.document_items i JOIN maka.parts p ON p.code = i.part_code
    WHERE i.number = d.number
) items ON true
WHERE d.kind = 'orders';
