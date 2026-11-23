# PRD — Traveloka Clone (Booking Platform)

| | |
|---|---|
| **Proyek** | Final Assignment — Backend Engineering Bootcamp (Microservices Study Case #1) |
| **Tim** | 2 developer (Dev A & Dev B) |
| **Bahasa** | Go (wajib untuk semua service) |
| **Infrastruktur** | Docker + Docker Compose (Infrastructure as Code) |
| **Status** | Draft v1.0 — 23 Nov 2026 |

---

## 1. Ringkasan

Membangun backend platform booking perjalanan (mirip Traveloka) untuk **pesawat** dan **hotel**. User bisa daftar/login, mencari penerbangan atau hotel dengan filter, menahan (hold) kursi/kamar sementara, lalu membayar (mock). Admin bisa mengelola inventory dan melihat analitik booking.

Fokus utama proyek ini adalah **backend microservices** — tidak ada frontend. Semua fitur diakses lewat REST API (dan diuji dengan Postman / k6).

### 1.1 Tujuan
1. Memenuhi **semua** functional & non-functional requirement di dokumen study case.
2. Menunjukkan arsitektur microservices yang benar: service ownership data, komunikasi sync (REST) + async (event), caching, monitoring, logging.
3. **Tidak ada double booking** — inventory tidak boleh minus dan tidak boleh terjual dua kali.

### 1.2 Di luar scope (Non-Goals)
- Frontend / mobile app.
- Payment gateway sungguhan (cukup mock).
- Pemilihan nomor kursi (seat map) — inventory pesawat dihitung per **kelas kabin** (jumlah kursi), bukan per nomor kursi.
- Penerbangan transit/multi-leg, round-trip dalam satu booking, refund parsial, promo/voucher, loyalty point.
- Email/SMS sungguhan (boleh hanya log).

---

## 2. Mapping Requirement dari PDF

Tabel ini jadi checklist utama. Setiap baris harus bisa didemokan.

| # | Requirement (PDF) | Di mana dipenuhi | Bagian PRD |
|---|---|---|---|
| F1 | Registration/login with JWT | `user-service` + JWT di `api-gateway` | §5.1 |
| F2 | Profile editing | `user-service` | §5.1 |
| F3 | Search flights/hotels with filters | `catalog-service` + Redis cache | §5.2 |
| F4 | Reserve with temporary holds | `booking-service` → `catalog-service` (hold 15 menit) | §5.3 |
| F5 | Payment processing (mock) | `payment-service` | §5.4 |
| F6 | Inventory management (admin) | `catalog-service` (admin endpoints) | §5.5 |
| F7 | Booking analytics (admin) | `analytics-service` (konsumsi event) | §5.6 |
| N1 | Search < 500 ms | Redis cache, index DB, pagination | §7.1 |
| N2 | 99% uptime booking service | Health check, restart policy, graceful shutdown, stateless | §7.2 |
| N3 | Semua API punya metrics | Middleware Prometheus di setiap service + Grafana | §7.3 |
| N4 | Password hashing bcrypt | `user-service` (cost 10–12) | §7.4 |
| N5 | Booking conflict dicegah | Conditional atomic update + idempotency key + state machine | §7.5 |
| T1 | REST/WebSocket API | Semua service expose REST | §6 |
| T2 | Minimal 3 microservices | 5 service + 1 gateway | §4 |
| T3 | Caching layer | Redis | §4.3 |
| T4 | Monitoring | Prometheus + Grafana | §7.3 |
| T5 | Logging | Structured JSON log (zerolog) + Loki + Promtail → Grafana | §7.3 |
| T6 | Docker | Dockerfile per service + `docker-compose.yml` | §8 |

---

## 3. Persona & Role

| Role | Deskripsi | Contoh aksi |
|---|---|---|
| **Guest** | Belum login | Search flight/hotel, lihat detail |
| **User** (`USER`) | Customer terdaftar | Edit profil, buat booking, bayar, lihat riwayat booking, cancel |
| **Admin** (`ADMIN`) | Pengelola platform | CRUD inventory, lihat analitik |

Role disimpan di tabel `users` dan dimasukkan ke klaim JWT (`role`). Admin pertama dibuat lewat seed/migration.

---

## 4. Arsitektur Sistem

### 4.1 Daftar Service

| Service | Tanggung jawab | Database | Owner |
|---|---|---|---|
| **api-gateway** | Single entry point, routing, verifikasi JWT, rate limit, request ID | — (Redis untuk rate limit) | Dev A |
| **user-service** | Register, login, refresh token, profil | `user_db` (PostgreSQL) | Dev A |
| **catalog-service** | Data flight & hotel, search + filter, inventory, **hold inventory** | `catalog_db` (PostgreSQL) | Dev A |
| **booking-service** | Membuat booking, state machine booking, expiry, riwayat booking | `booking_db` (PostgreSQL) | Dev B |
| **payment-service** | Mock payment, idempotency, publish hasil pembayaran | `payment_db` (PostgreSQL) | Dev B |
| **analytics-service** | Konsumsi event booking/payment, agregasi, endpoint analitik admin | `analytics_db` (PostgreSQL) | Dev B |

> Prinsip: **database per service**. Service lain tidak boleh query database milik service lain — harus lewat API atau event. Untuk kemudahan, boleh satu container PostgreSQL dengan database terpisah per service.

### 4.2 Diagram Arsitektur

```mermaid
flowchart LR
    C[Client / Postman / k6] --> GW[api-gateway]

    GW --> US[user-service]
    GW --> CS[catalog-service]
    GW --> BS[booking-service]
    GW --> PS[payment-service]
    GW --> AS[analytics-service]

    BS -- REST internal: hold / commit / release --> CS
    BS -- REST internal: get user --> US
    PS -- REST internal: validate booking --> BS

    BS -- publish --> MQ[(RabbitMQ)]
    PS -- publish --> MQ
    MQ -- consume --> BS
    MQ -- consume --> AS

    US --- UDB[(user_db)]
    CS --- CDB[(catalog_db)]
    BS --- BDB[(booking_db)]
    PS --- PDB[(payment_db)]
    AS --- ADB[(analytics_db)]

    CS --- R[(Redis)]
    GW --- R
    AS --- R

    P[Prometheus] -. scrape /metrics .-> GW & US & CS & BS & PS & AS
    G[Grafana] --> P
```

### 4.3 Tech Stack

| Kebutuhan | Pilihan | Catatan |
|---|---|---|
| Bahasa | Go 1.22+ | Wajib |
| HTTP framework | **Gin** | Dipakai di semua service termasuk gateway |
| Akses DB | **Campuran: GORM + raw SQL** | GORM untuk CRUD biasa (user, profil, master data, admin). Raw SQL (`db.Exec` / `db.Raw` lewat GORM) untuk query kritis: hold/commit/release inventory, conditional update status booking, sweeper (`FOR UPDATE SKIP LOCKED`), dan query agregasi analytics |
| Database | PostgreSQL 16 | Satu DB per service |
| Migration | `golang-migrate` | File migration di tiap service |
| Cache | Redis 7 | Search cache, rate limit, analytics cache |
| Message broker | RabbitMQ | Event async antar service (topic exchange `travel.events`) |
| Auth | JWT (`golang-jwt/jwt/v5`) + bcrypt (`golang.org/x/crypto/bcrypt`) | |
| Metrics | `prometheus/client_golang` + Prometheus + Grafana | |
| Logging | `zerolog` (JSON ke stdout) + **Loki + Promtail** | Promtail membaca log container Docker, kirim ke Loki, dicari lewat Grafana |
| API Gateway | **Ditulis sendiri di Go (Gin)** | Pakai `httputil.ReverseProxy` untuk forward request ke service |
| Config | Environment variable (`.env` + `envconfig`/`viper`) | |
| Testing | `testing` + `testify`, `testcontainers-go` (opsional), k6 untuk load test | |
| Container | Docker multi-stage build, Docker Compose | |

### 4.4 Pola Komunikasi

- **Sinkron (REST internal)** — dipakai jika caller butuh jawaban langsung:
  - `booking-service → catalog-service`: hold / commit / release inventory, ambil harga.
  - `payment-service → booking-service`: validasi booking masih bisa dibayar.
  - Endpoint internal diberi prefix `/internal/...`, **tidak** diekspos lewat gateway, diproteksi header `X-Internal-Token` (shared secret dari env).
- **Asinkron (RabbitMQ events)** — dipakai untuk efek samping yang tidak perlu ditunggu:
  - `payment.succeeded` / `payment.failed` → booking-service mengubah status booking.
  - Semua event `booking.*` & `payment.*` → analytics-service.
- Setiap request membawa header `X-Request-ID` (dibuat gateway) yang diteruskan ke semua panggilan internal dan dicatat di log → memudahkan tracing.

---

## 5. Functional Requirements (Detail)

### 5.1 User Management — `user-service`

**User stories**
- Sebagai guest, saya bisa register dengan email, password, nama, dan nomor HP.
- Sebagai user, saya bisa login dan mendapat access token + refresh token.
- Sebagai user, saya bisa melihat dan mengedit profil saya, serta mengganti password.

**Aturan bisnis**
- Email unik (case-insensitive), format email valid.
- Password minimal 8 karakter, mengandung huruf dan angka. Disimpan sebagai **hash bcrypt** (cost 10–12), tidak pernah dikembalikan di response atau dicatat di log.
- Access token JWT berlaku **15 menit**, klaim: `sub` (user_id), `role`, `exp`, `iat`, `jti`.
- Refresh token berlaku **7 hari**, disimpan di DB dalam bentuk **hash** (SHA-256); di-rotate setiap kali dipakai; logout = revoke refresh token.
- Login gagal mengembalikan pesan generik ("email atau password salah") — tidak membocorkan email mana yang terdaftar.
- Rate limit login: maks 5 percobaan / menit / IP (di gateway, Redis).
- Field yang bisa diedit: `full_name`, `phone`, `date_of_birth`, `gender`. Email tidak bisa diubah (simplifikasi).
- Ganti password wajib menyertakan password lama.

**Acceptance criteria**
- [ ] Register dengan email yang sudah ada → `409 Conflict`.
- [ ] Login benar → `200` + token; JWT bisa dipakai untuk endpoint yang butuh auth.
- [ ] Token kedaluwarsa / tidak valid → `401`.
- [ ] User biasa akses endpoint admin → `403`.
- [ ] Kolom `password_hash` di DB diawali `$2a$`/`$2b$` (bcrypt).

### 5.2 Search Flight & Hotel — `catalog-service`

**User stories**
- Sebagai user/guest, saya bisa mencari penerbangan berdasarkan asal, tujuan, tanggal, jumlah penumpang, dan kelas kabin, lalu memfilter & mengurutkan hasilnya.
- Sebagai user/guest, saya bisa mencari hotel berdasarkan kota, tanggal check-in/check-out, jumlah kamar & tamu, lalu memfilter & mengurutkan hasilnya.

**Filter & sort — Flight**

| Parameter | Wajib | Contoh |
|---|---|---|
| `origin`, `destination` (kode IATA) | Ya | `CGK`, `DPS` |
| `departure_date` | Ya | `2026-12-20` |
| `passengers` | Ya (default 1, maks 7) | `2` |
| `cabin_class` | Tidak (default ECONOMY) | `ECONOMY`, `BUSINESS` |
| `airlines` | Tidak | `GA,JT` |
| `min_price`, `max_price` | Tidak | `500000` |
| `departure_time_from`, `departure_time_to` | Tidak | `06:00`, `12:00` |
| `max_duration_minutes` | Tidak | `180` |
| `sort` | Tidak | `price_asc`, `price_desc`, `departure_asc`, `duration_asc` |
| `page`, `limit` | Tidak (default 1, 20; maks 50) | |

**Filter & sort — Hotel**

| Parameter | Wajib | Contoh |
|---|---|---|
| `city` | Ya | `Bali` |
| `check_in`, `check_out` | Ya (check_out > check_in, maks 14 malam) | `2026-12-20`, `2026-12-22` |
| `rooms`, `guests` | Ya | `1`, `2` |
| `min_price`, `max_price` (per malam) | Tidak | |
| `star_rating` | Tidak | `4,5` |
| `amenities` | Tidak | `wifi,pool` |
| `sort` | Tidak | `price_asc`, `price_desc`, `rating_desc` |
| `page`, `limit` | Tidak | |

**Aturan bisnis**
- Hanya tampilkan flight dengan `departure_at` di masa depan dan `available_seats >= passengers`.
- Hotel hanya tampil jika ada room type yang `available >= rooms` di **setiap** malam pada rentang tanggal.
- Hasil search boleh sedikit basi (cache), **tetapi** ketersediaan final selalu dicek ulang saat hold (§5.3). Ini trade-off yang disengaja untuk memenuhi target < 500 ms.
- Harga dalam **IDR, disimpan sebagai integer (BIGINT)** — jangan pakai float.

**Acceptance criteria**
- [ ] Search dengan filter mengembalikan hanya data yang sesuai.
- [ ] Response memiliki metadata pagination (`page`, `limit`, `total`).
- [ ] p95 latency search < 500 ms pada load test (§7.1).
- [ ] Parameter tidak valid (tanggal lalu, check_out ≤ check_in) → `400` dengan pesan jelas.

### 5.3 Booking dengan Temporary Hold — `booking-service` + `catalog-service`

Ini fitur paling kritis. Konsepnya: saat user membuat booking, inventory langsung **dikurangi sementara (hold)** selama **15 menit**. Jika dibayar dalam waktu itu → hold dikonfirmasi. Jika tidak → hold dilepas dan inventory kembali.

**User stories**
- Sebagai user, saya bisa memilih flight/room type, mengisi data penumpang/tamu, dan membuat booking yang menahan kursi/kamar selama 15 menit.
- Sebagai user, saya bisa melihat daftar & detail booking saya beserta status dan batas waktu bayar.
- Sebagai user, saya bisa membatalkan booking yang belum dibayar.

**State machine booking**

```mermaid
stateDiagram-v2
    [*] --> PENDING_PAYMENT: create booking (hold sukses)
    PENDING_PAYMENT --> CONFIRMED: payment.succeeded + commit hold sukses
    PENDING_PAYMENT --> EXPIRED: lewat 15 menit (sweeper)
    PENDING_PAYMENT --> CANCELLED: user cancel
    PENDING_PAYMENT --> PENDING_PAYMENT: payment.failed (boleh coba bayar lagi selama hold aktif)
    CONFIRMED --> [*]
    EXPIRED --> [*]
    CANCELLED --> [*]
```

Transisi status hanya boleh terjadi sesuai diagram di atas. Update status selalu berbentuk conditional: `UPDATE bookings SET status='CONFIRMED' WHERE id=$1 AND status='PENDING_PAYMENT'` — jika `rows affected = 0`, transisi ditolak.

**Alur create booking**

```mermaid
sequenceDiagram
    autonumber
    participant U as User
    participant GW as api-gateway
    participant BS as booking-service
    participant CS as catalog-service
    participant MQ as RabbitMQ

    U->>GW: POST /api/v1/bookings (Idempotency-Key)
    GW->>BS: forward + X-User-ID
    BS->>BS: cek Idempotency-Key (sudah ada? kembalikan booking lama)
    BS->>BS: insert booking status=PENDING_PAYMENT (draft)
    BS->>CS: POST /internal/holds {booking_id, item, qty, dates}
    CS->>CS: BEGIN; UPDATE inventory SET available = available - qty WHERE ... AND available >= qty; insert hold (expires_at = now+15m); COMMIT
    alt stok cukup
        CS-->>BS: 201 {hold_id, unit_price, expires_at}
        BS->>BS: simpan hold_id, total_price, expires_at
        BS->>MQ: publish booking.created
        BS-->>U: 201 {booking_code, status=PENDING_PAYMENT, expires_at, total}
    else stok habis
        CS-->>BS: 409 INSUFFICIENT_INVENTORY
        BS->>BS: hapus/tandai booking FAILED
        BS-->>U: 409 "Kursi/kamar tidak tersedia"
    end
```

**Alur pembayaran & konfirmasi**

```mermaid
sequenceDiagram
    autonumber
    participant U as User
    participant PS as payment-service
    participant BS as booking-service
    participant CS as catalog-service
    participant MQ as RabbitMQ

    U->>PS: POST /api/v1/payments {booking_id, method} (Idempotency-Key)
    PS->>BS: GET /internal/bookings/{id} (cek owner, status, expires_at, amount)
    BS-->>PS: PENDING_PAYMENT, belum expired
    PS->>PS: simulasi pembayaran → SUCCESS / FAILED
    PS->>MQ: publish payment.succeeded / payment.failed
    PS-->>U: 201 {payment_id, status}
    MQ->>BS: payment.succeeded
    BS->>CS: POST /internal/holds/{hold_id}/commit
    alt hold masih ACTIVE
        CS-->>BS: 200
        BS->>BS: status → CONFIRMED
        BS->>MQ: publish booking.confirmed
    else hold sudah RELEASED (race dengan expiry)
        CS-->>BS: 409
        BS->>BS: status → EXPIRED
        BS->>MQ: publish booking.expired + payment.refund_requested
    end
```

**Aturan bisnis**
- Durasi hold: **15 menit** (konfigurable via env `HOLD_TTL`).
- Satu booking = satu item (1 flight **atau** 1 room type untuk rentang tanggal) — menyederhanakan logika hold.
- Maks 7 penumpang per booking flight; maks 5 kamar per booking hotel.
- Data penumpang (flight): nama lengkap, tanggal lahir, nomor identitas (dummy). Data tamu (hotel): nama pemesan + nama tamu utama.
- **Harga di-snapshot** ke tabel booking saat hold dibuat, sehingga perubahan harga oleh admin tidak memengaruhi booking yang sudah dibuat.
- Booking code unik, format mudah dibaca: `TRV-XXXXXX` (6 karakter alfanumerik).
- **Idempotency**: header `Idempotency-Key` wajib di `POST /bookings`. Key yang sama dari user yang sama dalam 24 jam → kembalikan booking yang sama, tidak membuat hold baru.
- **Expiry sweeper**:
  - `catalog-service`: setiap 30 detik, release hold `ACTIVE` yang `expires_at < now()` → kembalikan inventory (pakai `FOR UPDATE SKIP LOCKED` agar aman jika ada > 1 replica).
  - `booking-service`: setiap 30 detik, ubah booking `PENDING_PAYMENT` yang lewat `expires_at` menjadi `EXPIRED`, publish `booking.expired`.
- **Cancel** oleh user hanya untuk status `PENDING_PAYMENT` → panggil release hold → status `CANCELLED`. Cancel booking `CONFIRMED` di luar scope (refund).
- User hanya bisa melihat/mengubah booking miliknya sendiri (cek `user_id` dari JWT) → selain itu `404`.

**Acceptance criteria**
- [ ] Booking sukses mengurangi `available` di inventory sesuai qty.
- [ ] Jika stok tinggal 1 dan 50 request booking dikirim bersamaan → tepat **1** sukses, 49 lainnya `409`; `available` tidak pernah negatif (dibuktikan dengan test konkuren).
- [ ] Booking yang tidak dibayar dalam 15 menit berubah jadi `EXPIRED` dan inventory kembali.
- [ ] Mengirim ulang request dengan `Idempotency-Key` yang sama tidak membuat booking/hold ganda.
- [ ] Booking hotel 3 malam gagal jika salah satu malam penuh (tidak ada hold parsial).

### 5.4 Payment (Mock) — `payment-service`

**User stories**
- Sebagai user, saya bisa membayar booking `PENDING_PAYMENT` dengan metode mock (`VIRTUAL_ACCOUNT`, `CREDIT_CARD`, `EWALLET`).
- Sebagai user, saya bisa melihat status pembayaran.

**Aturan bisnis**
- Amount diambil dari booking-service, **bukan** dari input client.
- Simulasi hasil pembayaran (deterministik agar mudah dites):
  - Default → `SUCCESS`.
  - Field `simulate` di request body (`"success"` | `"failed"`) atau nomor kartu dummy `4000 0000 0000 0002` → `FAILED`.
  - Opsional: delay acak 100–500 ms untuk meniru latensi gateway.
- Idempotency: header `Idempotency-Key` wajib; satu booking hanya boleh punya **satu** payment `SUCCESS` (unique partial index).
- Setiap hasil dipublish sebagai event (`payment.succeeded` / `payment.failed`).
- Jika menerima event `payment.refund_requested`, ubah status payment menjadi `REFUNDED` (mock).
- Tidak menyimpan data kartu (simpan hanya 4 digit terakhir).

**Acceptance criteria**
- [ ] Bayar booking milik user lain → `404`.
- [ ] Bayar booking yang sudah `EXPIRED`/`CONFIRMED` → `409`.
- [ ] Payment sukses → dalam beberapa detik booking menjadi `CONFIRMED`.
- [ ] Double submit dengan key yang sama → satu payment saja.

### 5.5 Inventory Management (Admin) — `catalog-service`

**User stories**
- Sebagai admin, saya bisa CRUD airline, airport, flight beserta jumlah kursi & harga per kelas.
- Sebagai admin, saya bisa CRUD hotel, room type, dan mengatur jumlah kamar & harga per tanggal (termasuk bulk untuk rentang tanggal).

**Aturan bisnis**
- Mengurangi `total` kursi/kamar **tidak boleh** membuat `available` < 0 (artinya tidak boleh di bawah jumlah yang sudah ter-hold/terjual) → `409`.
- Flight yang sudah punya booking tidak bisa dihapus permanen, hanya di-nonaktifkan (`is_active=false`, soft delete).
- Setiap perubahan inventory/harga harus **meng-invalidate cache search** yang terkait (§7.1).
- Semua aksi admin dicatat di log dengan `admin_id` (audit trail sederhana).

**Acceptance criteria**
- [ ] Admin bisa menambah flight baru dan flight tersebut muncul di hasil search.
- [ ] Admin set inventory kamar 1–31 Desember dalam satu request bulk.
- [ ] Perubahan harga oleh admin langsung terlihat di search berikutnya (cache ter-invalidate).

### 5.6 Booking Analytics (Admin) — `analytics-service`

**User stories**
- Sebagai admin, saya bisa melihat ringkasan performa booking dalam rentang tanggal tertentu.

**Metrik yang disediakan**

| Metrik | Keterangan |
|---|---|
| Total booking per status | created / confirmed / expired / cancelled |
| Revenue | Total `amount` dari booking `CONFIRMED`, per hari / per produk (flight vs hotel) |
| Conversion rate | `confirmed / created` |
| Expiry rate | `expired / created` (indikator pembayaran gagal/ditinggal) |
| Top 5 rute pesawat | berdasarkan jumlah booking confirmed |
| Top 5 hotel | berdasarkan jumlah booking confirmed / room-nights |
| Payment success rate | `succeeded / (succeeded + failed)` |

**Aturan bisnis**
- Data analitik dibangun dari **event** (`booking.*`, `payment.*`) — analytics-service tidak membaca DB service lain.
- Consumer harus **idempotent**: simpan `event_id` yang sudah diproses (tabel `processed_events`) agar event yang terkirim ulang tidak dihitung dua kali.
- Hasil query analitik di-cache di Redis 5 menit.
- Data boleh tertinggal (eventual consistency) beberapa detik.

**Acceptance criteria**
- [ ] Setelah 1 booking confirmed, angka revenue & total confirmed bertambah dalam < 10 detik.
- [ ] Mengirim event yang sama dua kali tidak mengubah angka.

---

## 6. API Specification (Ringkas)

Konvensi:
- Base URL publik: `http://localhost:8080/api/v1` (gateway). Versi di path (`/v1`).
- Format JSON, `snake_case`. Waktu dalam ISO-8601 UTC.
- Auth: `Authorization: Bearer <access_token>`.
- Format response standar:

```json
// sukses
{ "data": { ... }, "meta": { "page": 1, "limit": 20, "total": 134 } }

// error
{ "error": { "code": "INSUFFICIENT_INVENTORY", "message": "Kursi tidak tersedia", "request_id": "c1f..." } }
```

- HTTP status yang dipakai: `200, 201, 400, 401, 403, 404, 409, 422, 429, 500, 503`.

### 6.1 Endpoint Publik (lewat gateway)

| Method | Path | Auth | Service | Keterangan |
|---|---|---|---|---|
| POST | `/auth/register` | — | user | Register |
| POST | `/auth/login` | — | user | Login → access + refresh token |
| POST | `/auth/refresh` | — | user | Rotate refresh token |
| POST | `/auth/logout` | User | user | Revoke refresh token |
| GET | `/users/me` | User | user | Lihat profil |
| PATCH | `/users/me` | User | user | Edit profil |
| PUT | `/users/me/password` | User | user | Ganti password |
| GET | `/flights/search` | — | catalog | Search flight + filter |
| GET | `/flights/{id}` | — | catalog | Detail flight + kelas & harga |
| GET | `/hotels/search` | — | catalog | Search hotel + filter |
| GET | `/hotels/{id}` | — | catalog | Detail hotel + room types tersedia (`?check_in=&check_out=`) |
| GET | `/airports` | — | catalog | Daftar bandara (untuk autocomplete) |
| POST | `/bookings` | User | booking | Buat booking + hold (header `Idempotency-Key`) |
| GET | `/bookings` | User | booking | Riwayat booking milik user (`?status=`) |
| GET | `/bookings/{id}` | User | booking | Detail booking |
| POST | `/bookings/{id}/cancel` | User | booking | Cancel booking `PENDING_PAYMENT` |
| POST | `/payments` | User | payment | Bayar booking (header `Idempotency-Key`) |
| GET | `/payments/{id}` | User | payment | Status pembayaran |
| | **Admin** | | | |
| POST/GET/PUT/DELETE | `/admin/airlines`, `/admin/airports` | Admin | catalog | Master data |
| POST/GET/PUT/DELETE | `/admin/flights[/{id}]` | Admin | catalog | CRUD flight |
| PUT | `/admin/flights/{id}/inventory` | Admin | catalog | Set kursi & harga per kelas |
| POST/GET/PUT/DELETE | `/admin/hotels[/{id}]` | Admin | catalog | CRUD hotel |
| POST/PUT/DELETE | `/admin/hotels/{id}/room-types[/{rtId}]` | Admin | catalog | CRUD room type |
| PUT | `/admin/room-types/{rtId}/inventory` | Admin | catalog | Bulk set kamar & harga per rentang tanggal |
| GET | `/admin/bookings` | Admin | booking | Semua booking + filter |
| GET | `/admin/analytics/summary` | Admin | analytics | `?from=&to=` ringkasan |
| GET | `/admin/analytics/revenue` | Admin | analytics | `?from=&to=&group_by=day\|product` |
| GET | `/admin/analytics/top-routes` | Admin | analytics | Top rute |
| GET | `/admin/analytics/top-hotels` | Admin | analytics | Top hotel |

Setiap service juga expose:
- `GET /healthz` (liveness), `GET /readyz` (readiness: cek DB, Redis, RabbitMQ)
- `GET /metrics` (Prometheus)

### 6.2 Endpoint Internal (tidak diekspos gateway)

| Method | Path | Dipanggil oleh | Keterangan |
|---|---|---|---|
| POST | `catalog: /internal/holds` | booking | Buat hold `{booking_id, item_type, item_id, cabin_class?, check_in?, check_out?, qty}` → `{hold_id, unit_price, total_price, expires_at}` |
| POST | `catalog: /internal/holds/{id}/commit` | booking | Hold → `COMMITTED` (hanya jika `ACTIVE`) |
| POST | `catalog: /internal/holds/{id}/release` | booking | Hold → `RELEASED`, kembalikan inventory |
| GET | `booking: /internal/bookings/{id}` | payment | Data booking untuk validasi bayar |
| GET | `user: /internal/users/{id}` | booking | Data kontak user |

### 6.3 Contoh Request/Response

**POST /api/v1/bookings**
```json
// Header: Idempotency-Key: 7b0c9f2e-...
{
  "item_type": "FLIGHT",
  "flight_id": "a3c1...",
  "cabin_class": "ECONOMY",
  "passengers": [
    { "full_name": "Budi Santoso", "date_of_birth": "1999-04-12", "id_number": "3171xxxx" },
    { "full_name": "Siti Aminah", "date_of_birth": "2000-08-01", "id_number": "3171yyyy" }
  ],
  "contact": { "full_name": "Budi Santoso", "email": "budi@mail.com", "phone": "08123456789" }
}
```
```json
// 201 Created
{
  "data": {
    "id": "0f9e...",
    "booking_code": "TRV-8K2PQZ",
    "status": "PENDING_PAYMENT",
    "item_type": "FLIGHT",
    "quantity": 2,
    "unit_price": 1250000,
    "total_price": 2500000,
    "currency": "IDR",
    "expires_at": "2026-12-01T10:15:00Z"
  }
}
```

**POST /api/v1/payments**
```json
// Header: Idempotency-Key: 41d2...
{ "booking_id": "0f9e...", "method": "VIRTUAL_ACCOUNT", "simulate": "success" }
```
```json
// 201 Created
{ "data": { "id": "p_91a...", "booking_id": "0f9e...", "amount": 2500000, "status": "SUCCESS" } }
```

> Rekomendasi: buat **OpenAPI (Swagger) spec** per service (`swaggo/swag`) + Postman collection untuk demo.

---

## 7. Non-Functional Requirements (Detail & Cara Membuktikan)

### 7.1 Performance — Search < 500 ms
**Target:** p95 latency `GET /flights/search` dan `GET /hotels/search` < 500 ms (diukur di gateway) dengan data seed realistis (≥ 10.000 flight, ≥ 500 hotel, inventory 90 hari) dan 50 virtual user bersamaan.

**Strategi:**
1. **Redis cache-aside** untuk hasil search. Key = hash dari query yang sudah dinormalisasi (urutan parameter, uppercase kode IATA), mis. `search:flight:{sha1(query)}`. TTL **60 detik**.
2. **Invalidasi**: saat admin mengubah inventory/harga atau saat hold/commit/release terjadi, hapus key berdasarkan prefix rute/tanggal (mis. simpan index `search:idx:flight:CGK:DPS:2026-12-20` → set berisi cache key terkait). Alternatif sederhana: TTL pendek saja + versioning key.
3. **Index database**:
   - `flights (origin, destination, departure_date)`, `flight_inventories (flight_id, cabin_class)`.
   - `hotels (city)`, `room_inventories (room_type_id, date)`.
4. Pagination wajib (maks 50 item), select hanya kolom yang dibutuhkan, hindari N+1 query (pakai JOIN / `Preload` dengan hati-hati).
5. Connection pool DB disetel (`SetMaxOpenConns`, `SetMaxIdleConns`).

**Bukti:** script **k6** di folder `loadtest/` + screenshot dashboard Grafana (histogram latency p95).

### 7.2 Availability — 99% uptime booking service
99% ≈ maksimal ~7,2 jam downtime per bulan.

**Strategi:**
- Service **stateless** (state di DB/Redis) → bisa dijalankan > 1 replica (`docker compose up --scale booking-service=2`), di-load-balance oleh gateway/Nginx.
- `restart: unless-stopped` + `healthcheck` di Docker Compose.
- **Graceful shutdown**: tangkap `SIGTERM`, berhenti menerima request baru, selesaikan request berjalan (timeout 10 detik), tutup koneksi DB/MQ.
- **Timeout & retry** untuk semua panggilan internal (timeout 2 detik, retry maks 2x dengan backoff hanya untuk operasi idempotent).
- Opsional: circuit breaker (`sony/gobreaker`) untuk panggilan booking → catalog.
- Kegagalan analytics-service atau RabbitMQ **tidak boleh** menggagalkan create booking. Event kritis disimpan lewat **outbox pattern** (§15.1) sehingga terkirim begitu RabbitMQ pulih.

**Bukti:** dashboard Grafana panel `up{job="booking-service"}` dan rasio request sukses (non-5xx); demo matikan satu replica → API tetap jalan.

### 7.3 Observability — Metrics, Monitoring, Logging
**Metrics (wajib di semua API):** middleware Prometheus di setiap service yang mencatat:
- `http_requests_total{service, method, route, status}` (counter)
- `http_request_duration_seconds{service, method, route}` (histogram)
- `http_requests_in_flight{service}` (gauge)

Metrik bisnis tambahan:
- `bookings_created_total`, `bookings_confirmed_total`, `bookings_expired_total`
- `inventory_hold_conflicts_total` (hold gagal karena stok habis)
- `payments_total{status}`
- `search_cache_hits_total`, `search_cache_misses_total`

> Gunakan **route template** (`/bookings/:id`) sebagai label, **bukan** URL asli, agar tidak terjadi cardinality explosion.

**Monitoring:** Prometheus scrape semua `/metrics` tiap 15 detik. Grafana dashboard minimal:
1. RED dashboard per service (Rate, Errors, Duration p50/p95/p99).
2. Booking funnel (created → confirmed / expired).
3. Search latency + cache hit ratio.
4. Uptime (`up`) per service.

Opsional: alert rule Prometheus untuk error rate > 5% atau p95 search > 500 ms.

**Logging:** structured JSON ke stdout, field standar:
```json
{"level":"info","time":"2026-12-01T10:00:00Z","service":"booking-service","request_id":"c1f...","user_id":"u_12","method":"POST","path":"/api/v1/bookings","status":201,"latency_ms":84,"msg":"booking created","booking_id":"0f9e..."}
```
- Jangan pernah log password, token, atau nomor identitas penuh.
- **Loki + Promtail**: Promtail mengambil log semua container (via Docker service discovery) dan mengirimnya ke Loki dengan label `service`. Di Grafana (datasource Loki), log bisa dicari dengan LogQL, mis. `{service=~".+"} | json | request_id="c1f..."` untuk melihat jejak satu request lintas service.

### 7.4 Security
- Password: **bcrypt** cost 10–12.
- JWT ditandatangani HS256 dengan secret dari env (min 32 byte) — atau RS256 jika ingin gateway cukup memegang public key.
- Gateway memverifikasi JWT, lalu meneruskan `X-User-ID` dan `X-User-Role` ke service. Service internal tetap memvalidasi role untuk endpoint admin (defense in depth) dan hanya menerima header ini dari jaringan internal Docker.
- Endpoint internal pakai `X-Internal-Token`.
- Validasi input di semua endpoint (`go-playground/validator`), query SQL ter-parameterisasi (cegah SQL injection).
- Rate limiting di gateway (mis. 100 req/menit/IP umum, 5 req/menit untuk login).
- Secret di `.env` (tidak di-commit; sediakan `.env.example`).

### 7.5 Data Consistency — Mencegah Booking Conflict
Ini lapisan pertahanan terhadap double booking:

1. **Atomic conditional update (inti).** Hold dilakukan dengan satu statement yang mengecek dan mengurangi sekaligus:
   ```sql
   -- Flight
   UPDATE flight_inventories
      SET available_seats = available_seats - $qty, updated_at = now()
    WHERE flight_id = $1 AND cabin_class = $2 AND available_seats >= $qty;
   -- rows affected = 0  →  stok tidak cukup → 409
   ```
   ```sql
   -- Hotel (multi-malam, dalam satu transaksi)
   UPDATE room_inventories
      SET available_rooms = available_rooms - $qty
    WHERE room_type_id = $1 AND date >= $check_in AND date < $check_out
      AND available_rooms >= $qty;
   -- rows affected harus = jumlah malam, kalau kurang → ROLLBACK → 409
   ```
2. **Constraint database** sebagai jaring pengaman terakhir: `CHECK (available_seats >= 0 AND available_seats <= total_seats)`.
3. **State machine** dengan conditional update status (§5.3) → event yang terkirim dua kali tidak mengubah status dua kali.
4. **Idempotency key** di create booking & payment (unique index `(user_id, idempotency_key)`).
5. **Unique constraint**: satu hold per booking (`UNIQUE(booking_id)` di tabel `inventory_holds`), satu payment sukses per booking.
6. **Sweeper aman konkuren**: `SELECT ... FOR UPDATE SKIP LOCKED`.
7. **Consumer idempotent**: tabel `processed_events(event_id)`.

**Bukti:** integration test konkuren (50 goroutine booking stok 1 → tepat 1 sukses) + demo k6.

---

## 8. Data Model

> Semua `id` bertipe UUID. Kolom `created_at`, `updated_at` ada di semua tabel (tidak ditulis ulang). Harga = `BIGINT` (IDR).

### 8.1 user_db
```
users
  id, email (UNIQUE, lowercase), password_hash, full_name, phone,
  date_of_birth NULL, gender NULL, role ENUM('USER','ADMIN') DEFAULT 'USER'

refresh_tokens
  id, user_id FK, token_hash (UNIQUE), expires_at, revoked_at NULL
```

### 8.2 catalog_db
```
airlines          id, code (UNIQUE, mis. 'GA'), name, logo_url
airports          id, code (UNIQUE IATA, mis. 'CGK'), name, city, timezone

flights
  id, airline_id FK, flight_number, origin_code, destination_code,
  departure_at TIMESTAMPTZ, arrival_at TIMESTAMPTZ, duration_minutes,
  departure_date DATE (untuk index search), is_active BOOL
  INDEX (origin_code, destination_code, departure_date)

flight_inventories
  id, flight_id FK, cabin_class ENUM('ECONOMY','BUSINESS','FIRST'),
  total_seats INT, available_seats INT, price BIGINT
  UNIQUE (flight_id, cabin_class)
  CHECK (available_seats BETWEEN 0 AND total_seats)

hotels
  id, name, city, address, star_rating SMALLINT, rating NUMERIC(2,1),
  amenities TEXT[], description, is_active BOOL
  INDEX (city)

room_types
  id, hotel_id FK, name ('Deluxe King'), max_guests, bed_type, amenities TEXT[]

room_inventories
  id, room_type_id FK, date DATE, total_rooms INT, available_rooms INT, price BIGINT
  UNIQUE (room_type_id, date)
  CHECK (available_rooms BETWEEN 0 AND total_rooms)

inventory_holds
  id, booking_id (UNIQUE), item_type ENUM('FLIGHT','HOTEL'),
  flight_inventory_id NULL, room_type_id NULL, check_in NULL, check_out NULL,
  quantity INT, status ENUM('ACTIVE','COMMITTED','RELEASED'), expires_at
  INDEX (status, expires_at)
```

### 8.3 booking_db
```
bookings
  id, booking_code (UNIQUE), user_id, item_type ENUM('FLIGHT','HOTEL'),
  status ENUM('PENDING_PAYMENT','CONFIRMED','EXPIRED','CANCELLED','FAILED'),
  hold_id NULL, quantity, unit_price BIGINT, total_price BIGINT, currency 'IDR',
  item_snapshot JSONB   -- detail flight/hotel saat booking (nama airline, jam, nama hotel, dll.)
  contact_name, contact_email, contact_phone,
  idempotency_key, expires_at, confirmed_at NULL, cancelled_at NULL
  UNIQUE (user_id, idempotency_key)
  INDEX (user_id, created_at DESC), INDEX (status, expires_at)

booking_passengers   -- untuk flight & tamu hotel
  id, booking_id FK, full_name, date_of_birth NULL, id_number_masked NULL

outbox (lihat §15.1 — juga ada di payment_db)
  id BIGSERIAL, event_id UUID, event_type, payload JSONB, published_at NULL
  INDEX (published_at) WHERE published_at IS NULL
```

### 8.4 payment_db
```
payments
  id, booking_id, user_id, amount BIGINT, method ENUM('VIRTUAL_ACCOUNT','CREDIT_CARD','EWALLET'),
  status ENUM('PENDING','SUCCESS','FAILED','REFUNDED'), card_last4 NULL,
  failure_reason NULL, idempotency_key, paid_at NULL
  UNIQUE (user_id, idempotency_key)
  UNIQUE (booking_id) WHERE status = 'SUCCESS'
```

### 8.5 analytics_db
```
booking_facts
  booking_id (PK), item_type, user_id, status, total_price,
  route_key NULL ('CGK-DPS'), hotel_id NULL,
  created_at, confirmed_at NULL, expired_at NULL, cancelled_at NULL

payment_facts
  payment_id (PK), booking_id, status, amount, method, created_at

processed_events
  event_id (PK), processed_at
```

---

## 9. Event Catalog (RabbitMQ)

Exchange: `travel.events` (type `topic`, durable). Setiap consumer punya queue sendiri yang durable + dead-letter queue (`*.dlq`) untuk pesan yang gagal setelah 3x retry.

Envelope standar:
```json
{
  "event_id": "uuid",
  "event_type": "booking.confirmed",
  "occurred_at": "2026-12-01T10:05:00Z",
  "request_id": "c1f...",
  "data": { ... }
}
```

| Routing key | Publisher | Consumer | Payload `data` |
|---|---|---|---|
| `booking.created` | booking | analytics | booking_id, user_id, item_type, total_price, route_key/hotel_id, expires_at |
| `booking.confirmed` | booking | analytics | booking_id, confirmed_at |
| `booking.expired` | booking | analytics | booking_id |
| `booking.cancelled` | booking | analytics | booking_id |
| `payment.succeeded` | payment | booking, analytics | payment_id, booking_id, amount, method |
| `payment.failed` | payment | booking, analytics | payment_id, booking_id, reason |
| `payment.refund_requested` | booking | payment, analytics | booking_id, payment_id |

Aturan: delivery bersifat **at-least-once** → semua consumer wajib idempotent.

---

## 10. Infrastruktur & Struktur Repo

### 10.1 Docker Compose (container)
`api-gateway`, `user-service`, `catalog-service`, `booking-service`, `payment-service`, `analytics-service`, `postgres`, `redis`, `rabbitmq` (dengan management UI), `prometheus`, `grafana`, `loki`, `promtail`.

Semua service punya `healthcheck`, `restart: unless-stopped`, dan `depends_on` dengan `condition: service_healthy`. Satu perintah `docker compose up -d --build` harus menjalankan seluruh sistem, termasuk migration & seed data.

### 10.2 Struktur Repo (monorepo disarankan)
```
traveloka-clone/
├── docker-compose.yml
├── .env.example
├── Makefile                  # make up, make down, make migrate, make seed, make test, make loadtest
├── deploy/
│   ├── prometheus/prometheus.yml
│   ├── loki/loki-config.yml
│   ├── promtail/promtail-config.yml
│   └── grafana/              # provisioning datasource (Prometheus + Loki) + dashboard JSON
├── pkg/                      # shared library (dipakai semua service)
│   ├── logger/  middleware/  metrics/  response/  jwt/  rabbitmq/  idempotency/  outbox/
├── services/
│   ├── api-gateway/
│   ├── user-service/
│   │   ├── cmd/main.go
│   │   ├── internal/
│   │   │   ├── handler/      # HTTP layer
│   │   │   ├── service/      # business logic
│   │   │   ├── repository/   # DB access
│   │   │   ├── model/
│   │   │   └── config/
│   │   ├── migrations/
│   │   └── Dockerfile
│   ├── catalog-service/  booking-service/  payment-service/  analytics-service/
├── loadtest/                 # script k6
├── docs/                     # PRD ini, OpenAPI, diagram, Postman collection
└── README.md
```

Setiap service mengikuti **clean architecture sederhana**: `handler → service → repository`, dependency lewat interface agar mudah di-unit-test dengan mock.

---

## 11. Strategi Testing

| Level | Cakupan | Tool |
|---|---|---|
| Unit test | Logic di layer `service` (validasi, state machine, kalkulasi harga) — target coverage ≥ 60% | `testing`, `testify`, `mockery`/`gomock` |
| Integration test | Repository + DB asli: hold inventory, sweeper, idempotency | `testcontainers-go` atau DB test di Docker |
| Concurrency test | 50 goroutine booking stok terakhir → tepat 1 sukses | Go test |
| E2E / API test | Alur lengkap register → search → booking → bayar → confirmed | Postman/Newman |
| Load test | Search p95 < 500 ms, booking di bawah beban | k6 |

---

## 12. Milestone & Pembagian Kerja (2 Developer)

Pembagian dengan 2 developer mengikuti **alur data**, bukan jumlah service:
- **Dev A — "Pintu masuk & katalog" (sisi baca):** semua yang dilihat user sebelum booking + seluruh observability.
- **Dev B — "Transaksi & event" (sisi tulis):** semua yang terjadi setelah user menekan "Pesan" + seluruh RabbitMQ/outbox.

Titik temu keduanya hanya **satu kontrak**: endpoint internal hold (`/internal/holds`, `/commit`, `/release`) di §6.2. Kontrak ini dikunci di minggu 1 agar keduanya bisa kerja paralel.

| | **Dev A** | **Dev B** |
|---|---|---|
| Service | `api-gateway`, `user-service`, `catalog-service` | `booking-service`, `payment-service`, `analytics-service` |
| Shared `pkg/` | `logger`, `response`, `middleware`, `jwt`, `metrics` | `rabbitmq`, `outbox`, `idempotency` |
| Infra | Postgres, Redis, Prometheus, Grafana, Loki + Promtail | RabbitMQ (exchange, queue, DLQ) |
| Testing | Unit test A, k6 load test search, seed data (≥ 10.000 flight, ≥ 500 hotel) | Unit test B, **concurrency test double booking**, E2E Postman/Newman |
| Dokumen | OpenAPI service A, README setup | OpenAPI service B, skenario demo |

> Kenapa beban dianggap seimbang: service Dev A lebih banyak (CRUD admin catalog cukup besar + search + cache + seluruh observability), sedangkan service Dev B lebih sedikit kodenya tapi logikanya paling sulit (state machine, outbox, sweeper, race condition).

**Milestone (5 minggu)**

| Minggu | Dev A | Dev B | Deliverable bersama |
|---|---|---|---|
| **1 — Fondasi** | Monorepo, `docker-compose.yml` (Postgres, Redis, Prometheus, Grafana, Loki), `pkg/logger`, `response`, `middleware`, `metrics`, `jwt` | RabbitMQ di compose, `pkg/rabbitmq`, desain tabel `outbox`, skeleton booking/payment/analytics | **Kontrak dikunci**: OpenAPI endpoint internal hold (§6.2) + skema event (§9). Semua service `/healthz` & `/metrics` jalan |
| **2 — Core** | user-service lengkap, gateway (routing + JWT + request ID), catalog: CRUD admin + migration + seed | booking-service: create booking memakai **mock** catalog (sesuai kontrak), state machine, idempotency key | Bisa register, login, admin input data |
| **3 — Transaksi** | catalog: search + filter, **endpoint hold/commit/release + sweeper hold** | payment-service, `pkg/outbox` + relay, consumer `payment.*` di booking, sweeper booking | **Integrasi**: mock diganti catalog asli → booking → bayar → `CONFIRMED` end-to-end |
| **4 — NFR** | Redis cache search + invalidasi, rate limit, dashboard Grafana, k6 (p95 < 500 ms) | analytics-service (consumer idempotent + endpoint + cache), concurrency test, uji RabbitMQ mati (outbox) | Semua NFR terbukti dengan angka |
| **5 — Demo** | Bug fix, README, OpenAPI A | Bug fix, Postman collection, skenario demo | Gladi demo §13 |

**Aturan kerja berdua:**
- Branch per fitur + Pull Request; **yang review adalah developer lain** → keduanya paham seluruh sistem (penting saat presentasi/tanya jawab).
- Perubahan di `pkg/` atau kontrak API/event wajib disetujui berdua.
- **Pair programming** untuk dua bagian paling kritis: SQL hold inventory (milik A, dipakai B) dan alur payment → confirm (milik B).
- Sync singkat 15 menit tiap 2–3 hari: apa yang selesai, apa yang menghambat, apakah kontrak berubah.

**Rencana cadangan jika waktu mepet** (urutan yang dipotong lebih dulu):
1. Rate limit di gateway → cukup untuk endpoint login saja.
2. Filter search lanjutan (amenities, jam keberangkatan) → cukup filter wajib + harga.
3. Analytics → kurangi ke 3 metrik (total per status, revenue, conversion rate).
4. **Jangan** dipotong: hold inventory + concurrency test, outbox, metrics di semua API, bcrypt — ini inti requirement.

---

## 13. Skenario Demo (Definition of Done)

1. `docker compose up -d --build` → semua container healthy.
2. Register user → login → edit profil (tunjukkan hash bcrypt di DB).
3. Admin login → tambah flight CGK→DPS dengan 2 kursi ekonomi.
4. User search flight dengan filter → hasil muncul (tunjukkan cache hit kedua kalinya lebih cepat).
5. User A booking 2 kursi → `PENDING_PAYMENT`; User B coba booking → `409` (inventory habis).
6. User A bayar (mock success) → booking `CONFIRMED`.
7. Booking lain tidak dibayar → setelah `HOLD_TTL` (set 1 menit untuk demo) → `EXPIRED`, inventory kembali.
8. Jalankan concurrency test (50 request, stok 1) → tepat 1 sukses.
9. Admin buka analytics summary → angka sesuai.
10. Buka Grafana → RED dashboard, p95 search < 500 ms dari hasil k6, booking funnel.
11. Buka Grafana → Explore (Loki) → cari log berdasarkan `request_id` → terlihat jejak request lintas service.

---

## 14. Risiko & Mitigasi

| Risiko | Dampak | Mitigasi |
|---|---|---|
| Race condition saat hold | Double booking | Atomic conditional update + CHECK constraint + concurrency test |
| Payment sukses tepat saat hold expired | User bayar tapi tidak dapat tiket | Commit hold dicek ulang; jika gagal → `EXPIRED` + `payment.refund_requested` |
| RabbitMQ down | Booking tidak terkonfirmasi / analitik tertinggal | Outbox pattern (event tersimpan di DB, terkirim saat RabbitMQ pulih) + consumer idempotent |
| Cache basi | User lihat kursi tersedia padahal habis | TTL pendek + invalidasi; cek final saat hold (409 yang jelas) |
| Tim tidak sinkron | Integrasi telat | Kontrak API & event dikunci minggu 1, shared `pkg/`, integrasi rutin |
| Hanya 2 developer, beban besar | Fitur tidak selesai | Prioritas & rencana cadangan di §12; kerjakan inti requirement dulu |
| Scope creep | Tidak selesai | Pegang Non-Goals (§1.2) |

---

## 15. Keputusan Teknis

| # | Topik | Keputusan | Status |
|---|---|---|---|
| 1 | Framework HTTP | **Gin** | ✅ Disepakati |
| 2 | Akses DB | **Campuran**: GORM untuk CRUD, raw SQL untuk hold inventory, update status kondisional, sweeper, dan agregasi | ✅ Disepakati |
| 3 | API Gateway | **Ditulis sendiri di Go** (Gin + `httputil.ReverseProxy`) | ✅ Disepakati |
| 4 | Publish event | **Outbox pattern di `booking-service` dan `payment-service`** (shared `pkg/outbox`); service lain cukup publish langsung dengan retry (lihat §15.1) | ✅ Disepakati |
| 5 | Log terpusat | **Loki + Promtail** (dilihat di Grafana) | ✅ Disepakati |
| 6 | WebSocket | **Tidak dipakai** — semua API REST (requirement "REST/WebSocket" sudah terpenuhi dengan REST) | ✅ Disepakati |

### 15.1 Outbox Pattern — Kenapa Dipakai

**Masalahnya:** menyimpan data ke database dan mengirim event ke RabbitMQ adalah dua sistem yang berbeda, jadi tidak bisa dibungkus dalam satu transaksi. Contoh di `payment-service`:

```go
db.Create(&payment)                       // 1. payment SUCCESS tersimpan ✅
mq.Publish("payment.succeeded", payment)  // 2. RabbitMQ sedang down / service crash di sini ❌
```

Akibatnya: uang user "sudah terpotong", tapi `booking-service` tidak pernah dengar event `payment.succeeded` → booking tidak pernah `CONFIRMED`, lalu 15 menit kemudian jadi `EXPIRED`. Retry biasa tidak menolong kalau service-nya crash di antara langkah 1 dan 2.

**Solusinya (outbox):** event **tidak langsung** dikirim ke RabbitMQ, tapi disimpan dulu ke tabel `outbox` **dalam transaksi DB yang sama** dengan perubahan datanya. Jadi keduanya pasti tersimpan bersamaan atau tidak sama sekali. Lalu ada goroutine terpisah yang membaca tabel `outbox` dan mengirimkannya ke RabbitMQ.

```go
// Di handler/service: satu transaksi
db.Transaction(func(tx *gorm.DB) error {
    if err := tx.Create(&payment).Error; err != nil { return err }
    return tx.Create(&Outbox{EventType: "payment.succeeded", Payload: payloadJSON}).Error
})

// Goroutine relay (jalan tiap 1 detik)
// SELECT * FROM outbox WHERE published_at IS NULL ORDER BY id LIMIT 100 FOR UPDATE SKIP LOCKED
// → publish ke RabbitMQ → UPDATE outbox SET published_at = now() WHERE id = ...
```

```mermaid
sequenceDiagram
    participant S as payment-service
    participant DB as payment_db
    participant R as Outbox relay (goroutine)
    participant MQ as RabbitMQ
    S->>DB: BEGIN; INSERT payment; INSERT outbox; COMMIT
    loop tiap 1 detik
        R->>DB: ambil outbox yang belum published
        R->>MQ: publish event
        R->>DB: tandai published_at
    end
```

Kalau RabbitMQ mati, event tetap aman di tabel `outbox` dan otomatis terkirim begitu RabbitMQ hidup lagi. Event bisa terkirim dua kali (mis. crash setelah publish tapi sebelum `published_at` diisi) — ini aman karena semua consumer sudah idempotent lewat `event_id` (§9).

**Kapan dipakai:**

| Service | Event | Outbox? | Alasan |
|---|---|---|---|
| `payment-service` | `payment.succeeded/failed` | **Ya** | Event hilang = user sudah bayar tapi booking tidak terkonfirmasi |
| `booking-service` | `booking.*`, `payment.refund_requested` | **Ya** | Event hilang = data analitik salah, refund tidak diproses |
| Lainnya | — | Tidak perlu | Tidak ada event kritis |

**Biaya implementasi:** 1 tabel `outbox` + 1 goroutine relay (~80–100 baris Go). Taruh di `pkg/outbox` agar bisa dipakai ulang oleh kedua service.

**Spesifikasi `pkg/outbox`:**
- `outbox.Add(tx *gorm.DB, eventType string, payload any) error` — dipanggil di dalam transaksi bisnis; mengisi `event_id` (UUID) dan envelope standar (§9).
- `outbox.NewRelay(db, publisher, interval).Start(ctx)` — goroutine yang tiap 1 detik mengambil maks 100 baris `published_at IS NULL` (urut `id`, `FOR UPDATE SKIP LOCKED`), publish ke exchange `travel.events`, lalu mengisi `published_at`. Berhenti dengan rapi saat `ctx` dibatalkan (graceful shutdown).
- Gagal publish → baris dibiarkan, dicoba lagi di putaran berikutnya; catat metrik `outbox_publish_failures_total` dan gauge `outbox_pending_events`.
- Baris yang sudah `published_at` lebih dari 7 hari dihapus oleh job pembersih.

**Acceptance criteria:**
- [ ] Matikan RabbitMQ → lakukan pembayaran → nyalakan lagi RabbitMQ → booking tetap jadi `CONFIRMED` tanpa intervensi manual.
- [ ] Event yang terkirim dua kali tidak membuat data ganda di consumer.

---

## Lampiran A — Glossary

| Istilah | Arti |
|---|---|
| **Hold** | Penahanan sementara kursi/kamar selama user menyelesaikan pembayaran |
| **Commit hold** | Hold dikonfirmasi permanen setelah pembayaran sukses |
| **Release hold** | Hold dibatalkan, inventory dikembalikan |
| **Idempotency key** | ID unik dari client agar request yang dikirim ulang tidak diproses dua kali |
| **Sweeper** | Background worker yang secara berkala memproses hold/booking kedaluwarsa |
| **RED metrics** | Rate, Errors, Duration — tiga metrik dasar untuk setiap API |
| **Outbox pattern** | Menyimpan event di DB dalam transaksi yang sama dengan perubahan data, lalu dipublish oleh worker terpisah |
| **p95** | 95% request selesai di bawah angka ini |
