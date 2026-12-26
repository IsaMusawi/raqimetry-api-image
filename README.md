# raqimetry-image (`api/image`)

Internal microservice untuk mengelola penyimpanan, pengunduhan (streaming), metadata, pengecekan, dan penghapusan aset gambar (blog/aset) serta dokumen (PDF portofolio) pada ekosistem **raqimetry**.

Service ini berjalan sebagai **internal gRPC-only service (`:50052`)** di dalam external Docker network `raqimetry-net` dan **tidak diakses secara langsung oleh browser/frontend (`web/app`)**. Seluruh operasi file dari client selalu melalui `api/app` (Single Entry Point / BFF Gateway).

---

## Arsitektur & Alur Komunikasi

```text
[ api/app (BFF / Gateway) ]
            │
      gRPC (:50052)
            ▼
   ┌──────────────────┐
   │    api/image     │  ── HTTP (:8082) [Hanya health check & pprof non-prod]
   └───┬──────────┬───┘
       │          │
  SQL (:5432)  S3 API (:7070)
       │          ▼
       │    [ raqimetry-versitygw ]
       ▼     (Backend POSIX Volume)
[ raqimetry-postgres ]
  (Schema: media)
```

* **Internal gRPC-Only:** Seluruh operasi bisnis (upload, download, metadata, exists, delete) diekspos lewat gRPC Server di port `:50052`.
* **Tidak Memanggil `api/auth`:** Otorisasi request sudah sepenuhnya dijaga di lapisan `api/app`.
* **Streaming:** Upload menggunakan *client-streaming* dan download menggunakan *server-streaming* dengan ukuran chunk `GRPC_CHUNK_SIZE` (batas upload maksimal `20MB`).
* **Atomic Rollback S3:** Jika penyimpanan metadata ke PostgreSQL gagal setelah upload ke VersityGW berhasil, objek di S3 akan otomatis dihapus kembali.

---

## Tech Stack

* **Bahasa & Framework:** Go 1.23, `go.uber.org/fx` (Dependency Injection & `fx.Lifecycle` untuk *graceful shutdown*), `go.uber.org/zap` (*structured logging*)
* **gRPC:** `google.golang.org/grpc`, Protobuf v3 (`proto/image/v1/image.proto`)
* **HTTP Engine Minimal:** Custom package `internal/engine` yang membungkus `gin.New()` dalam `RequestHandler{Gin *gin.Engine}` **tanpa Elastic APM**
* **Database Metadata:** PostgreSQL (`raqimetry-postgres:5432`, host `127.0.0.1:5433`) via `pgxpool` (`MaxConns: 15`, `MinConns: 2`, `MaxConnLifetime: 30m`) pada schema `media`
* **Object Storage:** Versity S3 Gateway (`raqimetry-versitygw:7070`) dengan backend mode **POSIX** yang di-mount ke Docker volume `raqimetry-versitygw-data` (`/data`)
* **Migrasi Database:** Golang CLI (`cmd/migrate/main.go`) berbasis `golang-migrate/migrate/v4`

---

## Struktur Direktori

```text
api/image/
├── cmd/
│   ├── main.go                       # Entrypoint Uber fx (HTTP health check + gRPC server)
│   └── migrate/main.go               # CLI migrasi schema media
├── internal/
│   ├── config/                       # Env loader & EnvSnapshot (IsProd, AccessControlAllowOrigin)
│   ├── database/postgres.go          # pgxpool + fx.Lifecycle ping/close
│   ├── engine/engine.go              # Custom Gin engine (tanpa APM) + middleware default
│   ├── handler/
│   │   ├── grpc/image_handler.go     # Implementasi ImageService gRPC server
│   │   └── rest/                     # Minimal REST health check
│   ├── logger/                       # Zap logger wrapper
│   ├── repository/file_repository.go # Query CRUD ke tabel media.files
│   ├── service/file_service.go       # Validasi ukuran, tipe file, S3 + DB orchestration
│   └── storage/s3.go                 # Client S3 (AWS SDK v2 untuk VersityGW)
├── migrations/                       # SQL migration files (schema media & tabel media.files)
├── model/
│   ├── constant/                     # Konstanta lokal (APP_NAME, ERR_MESSAGE_RESULT, PANIC_TITLE, MAX_UPLOAD_SIZE, GRPC_CHUNK_SIZE, FILE_TYPE_*)
│   └── dto/                          # Struct FileRecord
├── proto/image/v1/                   # Kontrak image.proto & hasil generate (*.pb.go)
├── Dockerfile
├── docker-compose.yml                # Service raqimetry-image + raqimetry-versitygw (network: raqimetry-net)
└── go.mod
```

---

## Detail Implementasi Utama

### 1. Custom HTTP Engine (`internal/engine/engine.go`)
Membungkus `gin.New()` tanpa Elastic APM dengan urutan middleware default:
1. `RecoveryMiddleware(log)` — menangkap panic, mencatat log (`endpoint`, `panic`), mengembalikan JSON HTTP `500` dengan `constant.ERR_MESSAGE_RESULT`.
2. `SecurityHeaderMiddleware(envSnap)` — aktif saat `IsProd` (`Content-Type`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN`, `Strict-Transport-Security`, `Cache-Control: no-store`, `Pragma: no-cache`).
3. `CORSMiddleware(envSnap)` — ketat saat `IsProd` menggunakan `AccessControlAllowOrigin`, terbuka (`*`) saat non-prod (`POST,HEAD,PATCH,OPTIONS,GET,PUT`).
4. `OptionsShortCircuitMiddleware()` — langsung membalas HTTP `200 OK` untuk request `OPTIONS`.
5. `RegisterPprof(envSnap, engine)` — endpoint `/debug/pprof/*` hanya aktif saat `!IsProd`.
6. `NoRoute` mengembalikan JSON `404` (`"message": "Page not found", "code": 404`) dan `SetTrustedProxies(nil)`.
7. Base route health check: `GET /raqimetry-image` dan `GET /raqimetry-image/`.

### 2. Kontrak gRPC (`image.v1.ImageService`)
| RPC Method | Tipe | Deskripsi |
| :--- | :--- | :--- |
| `UploadFile` | Client-streaming | Menerima pesan `Meta` lalu `Chunk` bytes (maks. `20MB`). Menyimpan object ke VersityGW dengan key `<file_type>/<uuid><ext>` lalu menyimpan metadata ke `media.files`. |
| `DownloadFile` | Server-streaming | Mengirim pesan `Meta` diikuti `Chunk` bytes sebesar `constant.GRPC_CHUNK_SIZE`. |
| `GetFileMetadata` | Unary | Mengambil metadata file berdasarkan `id` (UUID). |
| `CheckFileExists` | Unary | Mengecek keberadaan file di `media.files` (mengembalikan `bool exists`). |
| `DeleteFile` | Unary | Menghapus object fisik di VersityGW lalu menghapus metadata di `media.files`. |

### 3. Skema Database (`media.files`)
Menyimpan metadata seluruh aset yang dikelola service ini dengan kolom: `id`, `bucket`, `object_key`, `original_name`, `mime_type`, `file_type` (`image`, `document_pdf`, atau `other`), `size_bytes`, `is_public`, `uploaded_by`, dan `created_at`.

---

## Prasyarat & Setup

1. **External Docker Network & Database:** Pastikan network `raqimetry-net` dan container `raqimetry-postgres` sudah berjalan.
2. **File Environment:** Service membaca file environment dari repositori `env` terpisah (`../../env/api-image.env`). Pastikan file tersebut sudah tersedia dan mencakup variabel untuk aplikasi, koneksi PostgreSQL (`raqimetry-postgres:5432`), koneksi S3 (`raqimetry-versitygw:7070`), serta kredensial root VersityGW (`ROOT_ACCESS_KEY` & `ROOT_SECRET_KEY`).

---

## Cara Menjalankan

### 1. Generate Kode Protobuf (jika `image.proto` berubah)
```bash
protoc --go_out=. --go_opt=paths=source_relative \
  --go-grpc_out=. --go-grpc_opt=paths=source_relative \
  proto/image/v1/image.proto
```

### 2. Jalankan Migrasi Database (dari WSL2)
Override `DB_HOST` dan `DB_PORT` ke port host PostgreSQL (`127.0.0.1:5433`) saat menjalankan dari luar container:
```bash
DB_HOST=127.0.0.1 DB_PORT=5433 go run cmd/migrate/main.go -action=up
```
Cek versi atau rollback:
```bash
DB_HOST=127.0.0.1 DB_PORT=5433 go run cmd/migrate/main.go -action=version
DB_HOST=127.0.0.1 DB_PORT=5433 go run cmd/migrate/main.go -action=down
```

### 3. Build & Jalankan Container
```bash
docker compose up -d --build
```

---

## Pengujian & Verifikasi

### 1. Health Check REST API
```bash
curl -s http://127.0.0.1:8082/raqimetry-image | jq
```

### 2. Cek gRPC Service Reflection (`grpcurl`)
```bash
docker run --rm --network host fullstorydev/grpcurl -plaintext \
  127.0.0.1:50052 list image.v1.ImageService
```
Output yang diharapkan:
```text
image.v1.ImageService.CheckFileExists
image.v1.ImageService.DeleteFile
image.v1.ImageService.DownloadFile
image.v1.ImageService.GetFileMetadata
image.v1.ImageService.UploadFile
```

### 3. Uji RPC `CheckFileExists`
```bash
docker run --rm --network host fullstorydev/grpcurl -plaintext -emit-defaults \
  -d '{"id":"00000000-0000-0000-0000-000000000001"}' \
  127.0.0.1:50052 image.v1.ImageService/CheckFileExists
```
*(Flag `-emit-defaults` digunakan agar field `false` tetap ditampilkan oleh serializer protobuf v3.)*

### 4. Cek File di VersityGW (POSIX) & Metadata PostgreSQL
```bash
# Lihat daftar bucket & isi folder di container versitygw
docker exec -it raqimetry-versitygw ls -la /data
docker exec -it raqimetry-versitygw find /data -maxdepth 4 -ls

# Cocokkan metadata di PostgreSQL
docker exec -it raqimetry-postgres psql -U postgres -d raqimetry -c \
  "SELECT id, bucket, object_key, original_name, mime_type, size_bytes, created_at FROM media.files ORDER BY created_at DESC LIMIT 10;"
```