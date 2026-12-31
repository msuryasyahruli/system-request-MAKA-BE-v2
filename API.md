# REST API Maka Logistic v2

Alamat lokal `http://127.0.0.1:8080`. Jalankan sesuai [petunjuk backend](README.md). Semua contoh penulisan di bawah ditujukan ke database demo lokal.

Respons JSON yang berhasil berisi `status: "success"`, `message`, serta `data` jika ada hasil. Pembuatan mengembalikan HTTP 201. Daftar transaksi memakai `pagination` berisi `currentPage`, `limit`, `totalPage`, dan `totalData`. Hasil kosong berupa array kosong dengan `totalPage: 0`. Detail permintaan memakai array berisi satu objek sesuai kontrak lama. Detail gudang berupa objek.

Untuk daftar, gunakan `page` mulai 1, `limit` 1–100 (default 10), `search`, `status`, `sort`, dan `direction=asc|desc`. Abaikan filter yang tidak dipakai. Pengurutan awal menampilkan entri terbaru. Parameter teks harus di-encode untuk URL. Tanggal berformat `YYYY-MM-DD`. Badan JSON dibatasi 1 MiB.

## 1. Permintaan pelanggan

| Metode | Path | Fungsi |
| --- | --- | --- |
| GET | `/pickup-request` | Cari nomor permintaan, PO, nama pemohon, part, atau supplier |
| POST | `/pickup-request` | Kirim multipart beserta satu atau beberapa lampiran |
| GET | `/pickup-request/{id}` | Detail termasuk `documents[]` dengan `id`, `name`, dan `size` dalam byte |
| GET | `/pickup-request/{id}/documents/{document}` | Unduh satu berkas milik permintaan sebagai attachment |
| PUT | `/pickup-request/{id}` | Ubah status melalui JSON, misalnya `{"shipment_status":"Finished"}` |
| DELETE | `/pickup-request/{id}` | Hapus permintaan beserta dokumennya secara permanen |

`{id}` dan `{document}` memakai UUID dari API. Pembuatan mengembalikan `data.id` dan `data.request_number` dengan awalan `REQ-P` atau `REQ-D`. Status awal `Waiting`. Pilihan lain adalah `On process`, `On delivery`, `Has arrived`, `Finished`. Untuk daftar, `sort` menerima `request`, `type`, `po`, `part`, `quantity`, `supplier`, `requester`, `date`, atau `status`.

Isi multipart menggunakan nama kolom berikut.

| Nama | Nilai |
| --- | --- |
| `request_type` | `Pickup` atau `Delivery`. Jika dihilangkan, API menganggapnya `Pickup` |
| `po_number`, `part_name`, `pickup_address`, `destination_address`, `supplier_name`, `requester_name` | Teks wajib, maksimal 1.000 karakter per kolom |
| `quantity` | Bilangan bulat positif |
| `dimensi_part` | Misalnya `40x30x20` |
| `weight`, `total_cbm` | Angka nonnegatif, pemisah desimal titik atau koma |
| `pickup_date` | Tanggal penjemputan atau pengiriman |
| `shipping_options` | `Air` atau `Ocean` |
| `import_documents` | Ulangi nama yang sama untuk 1–10 file. Maksimum 10 MiB per file dan 25 MiB total |

Lampiran disimpan dalam PostgreSQL sebagai `bytea`. Kolom `import_documents` di daftar dan detail tetap berupa teks nama berkas untuk tampilan lama dan ekspor XLSX. Tidak ada pemindaian malware pada lampiran.

## 2. Katalog dan transaksi gudang

| Metode | Path | Fungsi |
| --- | --- | --- |
| GET, POST | `/warehouse/suppliers` | Daftar nama supplier aktif atau buat supplier |
| GET | `/warehouse/suppliers?view=directory` | Kode, nama, kontak, status dan versi seluruh supplier |
| PUT | `/warehouse/suppliers/{code}` | Perbarui nama, kontak dan status berdasarkan versi |
| GET, POST | `/warehouse/parts` | Daftar barang atau buat barang dengan stok awal |
| PUT | `/warehouse/parts/{code}` | Ubah nama, kategori, supplier, dan stok berdasarkan versi saat dibaca |
| GET | `/warehouse/receivable-orders` | PO terbuka beserta supplier, gudang, dan jumlah pesanan per kode barang |
| GET, POST | `/warehouse/{kind}` | Cari atau buat dokumen |
| GET | `/warehouse/{kind}/{number}` | Detail dokumen, termasuk `data.values.items` dan opsi `nextStatuses` bila tersedia |
| PATCH | `/warehouse/{kind}/{number}/status` | Transisi PO atau pengiriman melalui JSON `{"status":"Diproses"}` |
| GET | `/warehouse/{kind}/export` | CSV seluruh hasil dengan filter dan urutan yang sama seperti daftar |

`{kind}` adalah `orders`, `receiving`, atau `shipping`. Server memberi nomor saat penyimpanan. Jangan mengirim nomor buatan klien. Kirim 1–100 item. `notes` opsional. Harga dalam rupiah bulat. Pencarian meliputi nomor dokumen, supplier, tujuan, referensi PO, dan resi. Filter `party` adalah nama supplier atau tujuan yang persis sama. `sort` menerima `number`, `date`, `party`, `qty`, `total`, atau `status`. Ringkasan `summary` menghitung seluruh dokumen untuk jenis tersebut. `receivedToday` berdasarkan tanggal dokumen di zona Asia/Jakarta.

### Supplier

`POST /warehouse/suppliers` menerima `name`, `code`, `email`, `phone` dan `address`. Nama wajib diisi. Jika kode tidak dikirim, server memberi kode berawalan `SUP-AUTO-`. Kode manual unik, disimpan dalam huruf kapital, dan tidak boleh menggunakan awalan tersebut. Status awal `Aktif`.

`PUT /warehouse/suppliers/{code}` menerima `name`, `email`, `phone`, `address`, `status` dan `version` dari direktori. Kode tetap. Jika alamat tidak dikirim, nilai sebelumnya dipertahankan. Baca ulang direktori saat menerima HTTP 409 `STALE_SUPPLIER`. Perubahan nama juga memperbarui referensi pada sparepart dan dokumen gudang. Supplier `Nonaktif` tidak dapat dipilih untuk PO atau sparepart baru.

### Katalog awal

Buat supplier sebelum barang. Gunakan `GET /warehouse/parts?search=filter&lowStock=true` untuk mencari barang dengan `stock <= minStock`. Batas bawaan adalah 20.

```http
POST /warehouse/suppliers
Content-Type: application/json

{"name":"PT Logistik Contoh"}
```

```http
POST /warehouse/parts
Content-Type: application/json

{"code":"SPL-001","name":"Filter","category":"Filter","supplier":"PT Logistik Contoh","price":45000,"stock":0,"minStock":3}
```

Jika `category` tidak disertakan saat membuat barang, kategori awalnya `Lainnya`. Untuk mengubah barang, kirim `name`, `category`, `supplier`, `stock` dan string `version` dari hasil terakhir `GET /warehouse/parts`. Kode, harga, dan stok minimum tetap. Jika menerima HTTP 409 `STALE_PART`, baca ulang barang dan periksa stok terbaru sebelum menyimpan lagi.

### Pesanan

```http
POST /warehouse/orders
Content-Type: application/json

{
  "date":"2026-12-12","estimatedDate":"2026-12-18",
  "warehouse":"Gudang Utama","supplier":"PT Logistik Contoh","method":"Darat",
  "items":[{"partCode":"SPL-001","quantity":10,"unitPrice":45000}]
}
```

Metode yang tersedia adalah `Air`, `Ocean`, `Darat`. Simpan `data.number` untuk penerimaan. PO berawal di `Menunggu` dan bisa diubah menjadi `Diproses`. Kedua status ini bisa dibatalkan dengan `Dibatalkan`. Hanya penerimaan yang sesuai dapat menetapkan `Selesai`.

### Penerimaan

Ganti `PO-1001` dengan nomor dari respons sebelumnya.

```http
POST /warehouse/receiving
Content-Type: application/json

{
  "date":"2026-12-18","reference":"PO-1001","supplier":"PT Logistik Contoh",
  "warehouse":"Gudang Utama","deliveryNote":"SJ-1",
  "items":[{"partCode":"SPL-001","quantity":10,"condition":"Baik","rack":"A-01"}]
}
```

Server membandingkan jumlah total setiap kode dengan PO. Jumlah diterima boleh nol. Jika ada selisih atau kondisi selain `Baik`, dokumen dicatat sebagai `Tidak Sesuai` tanpa menaikkan stok. Untuk koreksi, kirim penerimaan lengkap yang sesuai dengan PO. Saat `Diterima`, stok bertambah dan PO ditutup dalam transaksi yang sama. Tidak ada akumulasi penerimaan parsial.

### Pengiriman

```http
POST /warehouse/shipping
Content-Type: application/json

{
  "date":"2026-12-19","destination":"Cabang Bandung","address":"Jl. Contoh 1",
  "courier":"JNE Cargo","tracking":"RESI-001",
  "items":[{"partCode":"SPL-001","quantity":2,"weight":1.2,"remarks":"Rapuh"}]
}
```

`tracking` dan `remarks` opsional. `weight` minimal 0,01 kg per baris. Penyimpanan langsung mengurangi stok per kode, termasuk bila kode yang sama muncul beberapa kali. Jika satu barang tidak cukup, seluruh transaksi dibatalkan. Status `Siap Kirim` dapat menjadi `Perjalanan` atau `Tertunda`. Dari `Perjalanan` pilih `Terkirim` atau `Tertunda`. Dari `Tertunda` kembali ke `Perjalanan`. Transisi tidak mengubah stok.

## 3. Dashboard dan laporan

| Metode | Path | Fungsi |
| --- | --- | --- |
| GET | `/warehouse/dashboard` | Satu baris per PO, ringkasan jumlah PO, hitungan per status, supplier, jumlah barang di batas minimum |
| GET | `/warehouse/report?type=all&start=2026-12-01&end=2026-12-31` | CSV berdasarkan tanggal PO, termasuk kedua tanggal batas |

Dashboard memetakan PO `Menunggu` ke `Dipesan`, `Diproses` ke `Dikirim`, `Selesai` ke `Diterima`, dan `Dibatalkan` tetap sama. Ini adalah status PO masuk. Pengiriman keluar memiliki daftarnya sendiri. Gunakan nama status dashboard untuk filter `status` dan `type` laporan. `party` memfilter supplier, `search` mencari kode, supplier, dan nama barang. Pilihan `sort` adalah `kode`, `tanggal`, `supplier`, `sparepart`, `qty`.

CSV dikirim dengan UTF-8 BOM dan nama unduhan. HTTP 204 berarti hasil kosong. Batasi periode atau filter untuk laporan di atas 32 MiB.

## Kesalahan

Kesalahan aplikasi berbentuk JSON, misalnya `{"status":"error","code":"VALIDATION_ERROR","message":"Tanggal tidak valid.","fieldErrors":{"pickup_date":["Tanggal tidak valid."]}}`. Kode HTTP yang umum meliputi 400 (format), 403 (origin), 404 (tidak ditemukan), 409 (konflik), 413 (ukuran), 415 (jenis konten), 422 (validasi), 503 (layanan belum tersedia), dan 504 (batas waktu).
