# Seed mock Cloud

Gunakan `mock_data.sql` untuk database pengembangan yang sudah menjalankan migrasi sampai `024`. Seed menyiapkan dua arena, data lomba, dan 19 akun aktif dengan akses yang mencakup seluruh 10 role. Akun fixture menggunakan password uji yang sama, `KicauMock2026!`.

| Role | Contoh akun | Penugasan |
| --- | --- | --- |
| `ADMINISTRATOR_MEGA_APPS` | `admin`, `admin.a` | Hendra global serta Kemang dan Bandung. Budi di kedua arena. |
| `OPERATOR_MEGA_APPS` | `operator.a`, `operator.b` | Rudi Hartono di Kemang dan Agus Salim di Bandung. |
| `KOORDINATOR` | `admin`, `admin.a` | Hendra Wijaya di Kemang dan Budi Santoso di Bandung. |
| `JURI_KEPALA` | `juri.1`, `juri.4` | Dedi Supriadi di Kemang dan Fajar Nugroho di Bandung. |
| `JURI_LAPANGAN` | `juri.2`, `juri.3`, `lapangan.1`, `lapangan.2` | Eko Prasetyo, Wahyu Hidayat, Yoga Pratama, dan Taufik Hidayat di Kemang. Tiga nama terakhir juga ditugaskan di Bandung. |
| `JURI_MONITOR` | `monitor.1`–`monitor.4` | Rudi Junior dan Rizky Ramadhan di Kemang. Bayu Permana dan Arif Setiawan di Bandung. |
| `PEMILIK_BURUNG` | `peserta.1`–`peserta.4` | Global. |
| `PESERTA_LOMBA` | `peserta.1`–`peserta.4` | Global. |
| `PEMILIK_EVENT_ORGANIZER` | `admin`, `admin.a` | Global. |
| `SUPERADMIN` | `superadmin` | Global. |

Tambahkan `@mock.kicau.test` ke nama akun pada tabel untuk mendapatkan alamat email. `iam.user_roles` menyimpan role global. `iam.arena_user_roles` menyimpan penugasan dengan `arena_id`, sehingga satu akun dapat memegang role berbeda di setiap arena. Keduanya memakai katalog `iam.roles` yang sama.

## Menjalankan

Dari folder `cloud-app`, jalankan dengan `psql` pada database pengembangan yang sudah dimigrasikan. Sesuaikan port dan nama database.

```powershell
psql -X -h localhost -p 5433 -U postgres -d kicau_mania -W -1 -v ON_ERROR_STOP=1 -f db/seeds/mock_data.sql
```

Opsi `-1` dan `ON_ERROR_STOP=1` menerapkan seed dalam satu transaksi. Seed ulang menambahkan data yang belum ada dan mempertahankan password, data pengguna yang sudah diedit, serta status ronde yang tersimpan. Fixture menggunakan kunci stabil di `migration_ids.legacy` agar bisa diterapkan ulang pada database mock yang dimigrasikan.

Untuk menyiapkan akun Superadmin saja, gunakan opsi transaksi yang sama dengan `db/seeds/local_superadmin.sql`. Kedua seed memakai akun `superadmin@mock.kicau.test` yang sama. Pada desktop, akun ini tersedia lewat preset **Auto: Superadmin**.
