# PRD: Mini POS + Inventory Backend (Go)

**Status:** Draft v0.1\
**Pemilik:** ZamiFaiz24\
**Referensi:** Versi Laravel `laravel-mini-pos-backend-lab`

---

## 1. Latar Belakang dan Tujuan

Project ini adalah porting backend Mini POS + Inventory dari Laravel ke Go. Tujuan utamanya adalah **belajar Go secara serius** dengan domain yang sudah dipahami, bukan membangun produk siap produksi.

**Tujuan belajar:**

- Memahami pola backend Go: handler, service, repository, middleware, dan error handling
- Menguasai transaksi database dan row locking dengan SQL langsung (`pgx`)
- Membandingkan keputusan desain Laravel vs Go secara sadar, lalu mencatatnya
- Menghasilkan portofolio yang bisa dijelaskan saat interview Junior Backend Developer

**Non-tujuan:**

- Bukan untuk produksi, belum ada deployment ke cloud di fase awal
- Bukan frontend (tidak ada UI, Inertia, atau Vue dari versi lama)
- Tidak mengejar paritas fitur 100%, yang penting adalah pemahaman

---

## 2. Pengguna dan Role

| Role | Deskripsi | Akses |
| --- | --- | --- |
| **Admin** | Pengelola data master dan stok | Baca dan tulis data master, bisa melakukan penjualan |
| **Cashier** | Kasir | Baca data master, bisa melakukan penjualan, tidak bisa menulis data master |
| **Guest** | Tanpa login | Baca `categories`, `products`, `suppliers` |

---

## 3. Ruang Lingkup Fitur

### 3.1 Data Master (Category, Supplier, Product)

- CRUD untuk `categories`, `suppliers`, dan `products`
- Listing dengan pagination, search (nama atau SKU pada product), dan filter `category_id` serta `supplier_id`
- Validasi input di level request
- Response JSON yang konsisten
- **Aturan:** `stock` produk tidak bisa diubah lewat endpoint update. Stok berubah hanya lewat penjualan (dan seeder)

### 3.2 Autentikasi dan Otorisasi

- Login dengan email dan password, mengembalikan token
- Token dikirim lewat header `Authorization: Bearer {token}`
- Logout menghapus token yang sedang dipakai
- Middleware auth untuk endpoint terproteksi
- Middleware admin untuk endpoint tulis data master

### 3.3 Penjualan (Sale)

- Kasir membuat transaksi dengan satu atau lebih item
- Setiap item: `product_id` dan `quantity`
- Sistem menghitung harga dari harga produk saat itu dan menyimpannya sebagai snapshot (`price_at_sale`)
- Stok dikurangi, dan setiap pengurangan dicatat di `stock_movements`
- Transaksi bersifat **all-or-nothing**: jika satu item gagal, semua dibatalkan

### 3.4 Di Luar Scope (Fase Awal)

- Restock manual atau koreksi stok (sama dengan keterbatasan di versi Laravel)
- Refund atau pembatalan transaksi
- Laporan penjualan (akan masuk fase opsional)
- Queue, scheduler, dan notifikasi
- Multi-cabang

---

## 4. Alur Pengguna

### 4.1 Alur Login

1. Client kirim `POST /login` dengan email dan password
2. Server validasi input. Jika tidak valid, balas `422`
3. Server cari user berdasarkan email, lalu cek hash password
4. Jika gagal, balas `401` dengan pesan umum (jangan bocorkan apakah email ada)
5. Jika berhasil, buat token baru, simpan hash-nya di database, dan balas `200` dengan token dan data user

### 4.2 Alur Akses Endpoint Terproteksi

1. Client mengirim request dengan header `Authorization: Bearer {token}`
2. Middleware auth cari token di database berdasarkan hash-nya
3. Jika tidak ditemukan, balas `401`
4. Jika ditemukan, simpan user di context request, lalu lanjut ke handler
5. Untuk endpoint admin, middleware admin cek role. Jika bukan admin, balas `403`

### 4.3 Alur Penjualan (Inti Sistem)

1. Kasir kirim `POST /sales` dengan daftar item
2. Validasi input: minimal satu item, `product_id` harus ada, `quantity` minimal 1, dan tidak ada `product_id` yang duplikat
3. Mulai database transaction
4. Untuk setiap item: a. Ambil produk dengan `SELECT ... FOR UPDATE` (kunci baris) b. Cek `stock >= quantity`. Jika tidak, batalkan transaksi dan balas `422` dengan pesan yang jelas c. Hitung `subtotal = price * quantity` dalam satuan sen d. Simpan `sale_item` dengan snapshot harga e. Kurangi stok produk f. Catat `stock_movement` tipe `out`
5. Hitung total, update `sale`, lalu commit
6. Balas `201` dengan data transaksi lengkap
7. Jika terjadi error tak terduga, rollback otomatis dan balas `500`

```
POST /sales
  │
  ├─ validasi input ──(gagal)──► 422
  │
  BEGIN TX
  │
  ├─ untuk setiap item:
  │    ├─ SELECT product FOR UPDATE
  │    ├─ stok cukup? ──(tidak)──► ROLLBACK ──► 422
  │    ├─ insert sale_item (snapshot harga)
  │    ├─ kurangi stok
  │    └─ insert stock_movement (out)
  │
  ├─ update total sale
  COMMIT ──► 201
```

### 4.4 Alur Admin Mengelola Produk

1. Admin kirim `POST /products` dengan data produk
2. Validasi: `sku` harus unik, `category_id` harus ada, `price` tidak negatif, `stock` tidak negatif
3. Jika valid, simpan dan balas `201`
4. Update produk (`PUT /products/{id}`) tidak menerima field `stock`
5. Hapus produk yang sudah pernah terjual ditolak oleh database (foreign key restrict)

---

## 5. Aturan Bisnis

| ID | Aturan | Lapisan penegakan |
| --- | --- | --- |
| BR-01 | Stok tidak boleh negatif | Service (utama) + `CHECK (stock >= 0)` di database |
| BR-02 | Transaksi penjualan harus atomic | Database transaction |
| BR-03 | Penjualan tanpa item ditolak | Validasi request |
| BR-04 | Quantity harus lebih dari 0 | Validasi request dan service |
| BR-05 | `price_at_sale` adalah snapshot, tidak berubah walau harga produk berubah | Desain skema |
| BR-06 | Setiap pengurangan stok tercatat di `stock_movements` | Service, dalam transaksi yang sama |
| BR-07 | Kategori dan produk yang masih terpakai tidak boleh dihapus | Foreign key restrict |
| BR-08 | Supplier yang dihapus hanya melepas relasi produk | Foreign key set null |
| BR-09 | Riwayat penjualan tidak boleh hilang saat akun kasir dihapus | Foreign key restrict |
| BR-10 | Stok hanya berubah lewat penjualan atau seeder | Desain API (tidak ada field `stock` di update) |

---

## 6. Kebutuhan Non-Fungsional

- **Konsistensi:** tidak boleh ada kondisi stok negatif walau ada banyak request paralel
- **Keamanan:** password di-hash, token disimpan dalam bentuk hash, dan pesan error login tidak membocorkan informasi
- **Keterbacaan:** kode dipisah per lapisan (handler, service, repository) dan diberi komentar hanya jika keputusannya tidak jelas dari kode
- **Testabilitas:** logika bisnis di service bisa diuji tanpa HTTP
- **Konfigurasi:** semua konfigurasi lewat environment variable, tidak ada nilai hardcode untuk kredensial

---

## 7. Kriteria Selesai per Fase

### G0: Fondasi

- [ ] Project Go bisa dijalankan dengan `go run`
- [ ] PostgreSQL berjalan lewat `docker compose`
- [ ] Endpoint `GET /health` mengembalikan `200`
- [ ] Konfigurasi dibaca dari environment variable

### G1: Skema Database

- [ ] Migrasi `users`, `categories`, `suppliers`, `products`
- [ ] `CHECK (stock >= 0)` ada di tabel `products`
- [ ] Migrasi bisa dijalankan naik dan turun (up dan down)
- [ ] Seeder untuk admin, cashier, dan data dummy

### G2: Data Master

- [ ] CRUD category dan supplier berfungsi
- [ ] CRUD product berfungsi, dengan `stock` tidak bisa diubah lewat update
- [ ] Listing mendukung pagination, search, dan filter
- [ ] Validasi menolak input yang tidak valid dengan pesan yang jelas
- [ ] Test untuk minimal satu endpoint listing dan satu endpoint tulis

### G3: Auth dan Otorisasi

- [ ] Login mengembalikan token, dan password salah ditolak dengan `401`
- [ ] Endpoint terproteksi menolak request tanpa token dengan `401`
- [ ] Cashier mendapat `403` untuk endpoint tulis data master
- [ ] Logout menghapus token

### G4: Penjualan

- [ ] Penjualan berhasil mengurangi stok dan mencatat `stock_movements`
- [ ] Jika satu item stoknya kurang, seluruh transaksi dibatalkan (tidak ada sale, sale\_item, atau movement yang tersimpan)
- [ ] Penjualan tanpa item atau dengan quantity nol ditolak
- [ ] Test concurrency: beberapa request paralel untuk produk stok terbatas tidak membuat stok negatif
- [ ] Snapshot harga tetap benar setelah harga produk diubah

### G5: Refleksi dan Perbandingan (Opsional)

- [ ] Dokumen ADR untuk keputusan utama
- [ ] Ringkasan perbandingan Laravel vs Go (jumlah kode, kejelasan error, dan pengalaman transaksi)
- [ ] README yang bisa dibaca orang lain untuk menjalankan project

---

## 8. Keputusan Teknis

Keputusan berikut sudah disepakati untuk fase awal. Alasannya dicatat agar bisa dijadikan bahan refleksi nanti.

1. **Autentikasi: token opaque (mirip Sanctum).** Token acak disimpan dalam bentuk hash di tabel personal\_access\_tokens. Lebih sederhana daripada JWT dan tidak perlu mengelola masa berlaku atau pencabutan token secara terpisah.
2. **Router: chi.** Routing dan middleware-nya paling dekat dengan routes/api.php dan middleware Laravel, sehingga transisi dari Laravel terasa lebih ringan.
3. **Akses database: pgx dengan SQL langsung.** Tidak memakai ORM. Query, transaksi, dan SELECT ... FOR UPDATE ditulis sendiri supaya paham cara kerjanya.
4. **Restock: tidak ada di fase ini.** Sama seperti versi Laravel. Stok hanya berubah lewat penjualan dan seeder.

### 8.1 Struktur Folder (Ringkasan)

Struktur ini mengikuti pembagian lapisan. Handler menerima request, service berisi aturan bisnis, dan repository berisi SQL. Ketergantungan hanya mengarah ke dalam: handler memanggil service, service memanggil repository, dan model tidak bergantung pada lapisan lain.

```
pos-backend-go/
├── cmd/
│   ├── api/main.go          # entry point: baca config, buka DB, jalankan server
│   └── seed/main.go         # seeder admin, cashier, dan data dummy
├── internal/
│   ├── config/              # baca environment variable
│   ├── database/            # koneksi pgxpool dan helper transaksi
│   ├── router/              # setup chi, daftar route dan middleware
│   ├── middleware/          # auth (token), admin, recover, logging
│   ├── handler/             # terima request, panggil service, tulis response
│   ├── service/             # aturan bisnis, termasuk logika penjualan
│   ├── repository/          # query SQL per entitas
│   ├── model/               # struct domain (Product, Sale, dan lainnya)
│   ├── dto/                 # struct request dan response JSON
│   └── apperror/            # sentinel error dan pemetaan ke HTTP status
├── migrations/              # *.up.sql dan *.down.sql
├── tests/                   # integration test (httptest + PostgreSQL)
├── docs/                    # PRD, spesifikasi teknis, ADR
├── docker-compose.yml
├── .env.example
├── Makefile                 # perintah umum: run, test, migrate
├── go.mod
└── README.md
```

Padanan dengan Laravel: app/Http/Controllers menjadi internal/handler, app/Services menjadi internal/service, app/Models dan app/Http/Resources menjadi internal/model dan internal/dto, query Eloquent yang tersebar menjadi internal/repository yang terpusat, dan database/migrations menjadi migrations/.

Aturan yang dijaga: handler tidak menulis SQL dan tidak berisi aturan bisnis. Service tidak tahu soal HTTP sehingga bisa diuji langsung. Semua error bisnis berupa sentinel error di internal/apperror, lalu dipetakan ke status HTTP di satu tempat.

---

## 9. Dokumen Turunan (Rencana)

- **Spesifikasi teknis:** struktur folder, skema lengkap, dan kontrak API (request dan response)
- **ADR:** keputusan seperti `int64` untuk uang, `pgx` vs GORM, dan opaque token vs JWT
- **Test plan:** skenario per fase, termasuk test concurrency
- **Catatan belajar:** ringkasan pemetaan konsep Laravel ke Go yang ditemui sepanjang jalan
