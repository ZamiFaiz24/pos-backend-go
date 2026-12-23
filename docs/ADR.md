# ADR: Keputusan Arsitektur Mini POS Backend (Go)

**Status:** Accepted (fase awal)\
**Referensi:** PRD bagian 8, Spesifikasi Teknis bagian 1, 4, dan 5

ADR (Architecture Decision Record) mencatat satu keputusan per entri: konteksnya, pilihannya, alasannya, dan konsekuensinya. Entri yang sudah diterima tidak diubah. Kalau keputusan berubah, dibuat ADR baru yang menggantikan yang lama.

---

## ADR-001: Menggunakan Go dan PostgreSQL untuk port dari Laravel

**Status:** Accepted

**Konteks.** Project awal dibangun dengan Laravel dan SQLite, lalu diuji juga di MySQL dan PostgreSQL. Tujuan fase ini adalah belajar Go secara serius.

**Keputusan.** Backend ditulis ulang dengan Go, dan database utama adalah PostgreSQL.

**Alasan.** PostgreSQL punya `CHECK` constraint yang berlaku penuh, sehingga bisa menegakkan `stock >= 0` di level database. Temuan di README menunjukkan SQLite dan PostgreSQL berbeda dalam hal ini. Go juga memberi kesempatan belajar cara kerja HTTP server, konkurensi, dan error handling secara eksplisit.

**Konsekuensi.** Setup lebih berat daripada SQLite karena butuh server database. Ini diatasi dengan `docker compose`.

**Alternatif.** Tetap SQLite (mengurangi kekuatan constraint database), atau MySQL (sudah pernah dicoba di versi Laravel).

---

## ADR-002: Menggunakan chi sebagai router

**Status:** Accepted

**Konteks.** Go 1.22 sudah punya routing pattern bawaan di `net/http`. Ada juga library seperti chi dan Gin.

**Keputusan.** Memakai `github.com/go-chi/chi/v5`.

**Alasan.** Model middleware dan grouping route chi paling dekat dengan `routes/api.php` dan middleware Laravel, sehingga transisi lebih mudah dipahami. Tetap kompatibel dengan `net/http`, jadi tidak mengunci kode ke framework.

**Konsekuensi.** Ada satu dependensi tambahan. Kalau nanti ingin tanpa dependensi, migrasi ke `net/http` bawaan tidak sulit karena handler-nya tetap `http.Handler`.

**Alternatif.** `net/http` bawaan (lebih sedikit abstraksi), atau Gin dan Echo (lebih banyak fitur bawaan, tapi gaya berbeda).

---

## ADR-003: Autentikasi dengan opaque token mirip Sanctum

**Status:** Accepted

**Konteks.** Client (misalnya Postman) perlu login dan mengirim token di setiap request terproteksi.

**Keputusan.** Token dibuat sebagai string acak. Yang dikirim ke client adalah nilai asli, sedangkan database hanya menyimpan SHA-256 dari token tersebut, di tabel `personal_access_tokens`. Logout menghapus baris token yang dipakai.

**Alasan.** Sederhana dan mudah dicabut: cukup hapus baris di database. Pola ini sama dengan Sanctum, sehingga konsepnya bisa dibandingkan langsung. Kalau database bocor, token asli tidak ikut terbaca.

**Konsekuensi.** Setiap request terproteksi perlu satu query ke database untuk memvalidasi token. Ini bisa diterima untuk skala project ini.

**Alternatif.** JWT (tidak perlu query ke database, tapi pencabutan token jadi lebih rumit).

---

## ADR-004: Akses database dengan pgx dan SQL langsung, tanpa ORM

**Status:** Accepted

**Konteks.** Laravel memakai Eloquent. Di Go ada beberapa pilihan: ORM seperti GORM, atau driver dan SQL langsung.

**Keputusan.** Memakai `github.com/jackc/pgx/v5` dengan `pgxpool`, dan SQL ditulis langsung di package `repository`.

**Alasan.** Logika transaksi dan `SELECT ... FOR UPDATE` adalah inti dari project ini. Dengan SQL langsung, cara kerja lock dan transaksi terlihat jelas dan tidak tersembunyi di balik abstraksi. Ini sejalan dengan tujuan belajar.

**Konsekuensi.** Lebih banyak kode SQL yang ditulis manual, termasuk mapping hasil query ke struct. Query yang berulang bisa dirapikan nanti dengan `sqlc` jika perlu.

**Alternatif.** GORM (lebih cepat untuk CRUD, tapi menyembunyikan SQL yang sedang ingin dipelajari).

---

## ADR-005: Menyimpan uang sebagai integer sen

**Status:** Accepted

**Konteks.** Laravel memakai `decimal(10,2)`. Go tidak punya tipe decimal bawaan, dan `float64` tidak aman untuk uang karena ada masalah pembulatan.

**Keputusan.** Di database, semua nilai uang disimpan sebagai `BIGINT` dalam satuan sen dengan nama kolom berakhiran `_cents`. Di kode Go, nilainya memakai `int64`.

**Alasan.** Integer tidak punya masalah pembulatan. Perhitungan subtotal dan total menjadi perkalian dan penjumlahan bilangan bulat biasa. Ini juga sama dengan pendekatan `toCents` di `SaleService` Laravel.

**Konsekuensi.** Setiap konversi ke tampilan atau ke API perlu diformat. Di API, nilai dikirim sebagai string desimal, lihat ADR-007.

**Alternatif.** `shopspring/decimal` (lebih lengkap, tapi menambah dependensi dan kompleksitas untuk kebutuhan yang sederhana).

---

## ADR-006: Stok dijaga di dua lapisan, service dan database

**Status:** Accepted

**Konteks.** README versi Laravel mencatat bahwa `unsignedInteger` tidak konsisten di SQLite, MySQL, dan PostgreSQL. Stok tidak boleh negatif, dan aturan ini harus berlaku walau ada request paralel.

**Keputusan.** Lapisan pertama adalah pengecekan di `SaleService` dengan `SELECT ... FOR UPDATE` sebelum stok dikurangi. Lapisan kedua adalah `CHECK (stock >= 0)` di tabel `products`.

**Alasan.** Lapisan pertama memberi pesan error yang jelas untuk client. Lapisan kedua adalah jaring pengaman: kalau ada bug di service, database tetap menolak update. Di PostgreSQL, constraint ini berlaku penuh.

**Konsekuensi.** Logika stok ada di dua tempat. Ini disengaja, dan test harus memastikan keduanya konsisten.

**Alternatif.** Hanya di service (seperti Laravel di SQLite), atau hanya di database (pesan error kurang jelas).

---

## ADR-007: Konvensi kontrak API mengikuti Laravel, dengan empat penyesuaian

**Status:** Accepted

**Konteks.** Client yang sudah ada (Postman collection dari versi Laravel) bergantung pada bentuk response tertentu. Mempertahankan kontrak yang sama memudahkan perbandingan kedua versi.

**Keputusan.** Prefix `/api`, struktur `{"message", "data"}` untuk response sukses, dan `{"message"}` untuk error. Empat hal yang disesuaikan:

1. **Harga dikirim sebagai string desimal**, misalnya `"18000.00"`. Di database tetap integer sen (ADR-005). Alasan: menghindari float di client dan tetap mirip versi Laravel.
2. **Pagination memakai `data` dan `meta` yang disederhanakan**, tanpa `links`. Alasan: bentuk Laravel terlalu banyak untuk kebutuhan project ini. Bisa ditambah nanti kalau perlu.
3. **Error validasi memakai `errors` per field**, seperti Laravel. Alasan: client bisa menampilkan pesan per input.
4. **Pelanggaran foreign key dibalas `409 Conflict`**, bukan 422 atau 500. Alasan: client bisa membedakan “data masih dipakai” dari “input salah”.

**Konsekuensi.** Client versi Laravel perlu disesuaikan sedikit untuk bagian harga dan pagination. Perubahan ini didokumentasikan di spesifikasi.

---

## ADR-008: Tidak ada endpoint restock di fase awal

**Status:** Accepted

**Konteks.** Versi Laravel mencatat keterbatasan yang sama: stok hanya bisa bertambah lewat seeder dan berkurang lewat penjualan.

**Keputusan.** Fase ini tidak punya endpoint restock atau koreksi stok. Field `stock` juga tidak diterima di `PUT /api/products/{id}`.

**Alasan.** Menjaga ruang lingkup tetap kecil dan sama dengan versi Laravel, sehingga perbandingan kedua versi adil. Setiap perubahan stok tetap lewat proses yang tercatat.

**Konsekuensi.** Stok tidak bisa dikoreksi lewat API sampai fase berikutnya. Untuk latihan, data bisa diatur ulang lewat seeder.

**Revisit.** Dibuka lagi setelah G4 selesai, jika ingin menambah fitur restock dengan `stock_movements` tipe `in`.
