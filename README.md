# raqimetry-image (`api/image`)

Internal microservice for managing the storage, streaming downloads, metadata, existence checks, and deletion of image assets (blog/assets) and documents (portfolio PDFs) in the **raqimetry** ecosystem.

This service runs as an **internal gRPC-only service (`:50052`)** within the external Docker network `raqimetry-net` and is **not accessed directly by the browser/frontend (`web/app`)**. All file operations from clients always go through `api/app` (Single Entry Point / BFF Gateway).

---

## Architecture & Communication Flow

```text
[ api/app (BFF / Gateway) ]
            │
      gRPC (:50052)
            ▼
   ┌──────────────────┐
   │    api/image     │  ── HTTP (:8082) [Health check & non-prod pprof only]
   └───┬──────────┬───┘
       │          │
  SQL (:5432)  S3 API (:7070)
       │          ▼
       │    [ raqimetry-versitygw ]
       ▼     (POSIX Volume Backend)
[ raqimetry-postgres ]
  (Schema: media)
```

* **Internal gRPC-Only:** All business operations (upload, download, metadata, exists, delete) are exposed via the gRPC Server on port `:50052`.
* **Does Not Call `api/auth`:** Request authorization is fully handled at the `api/app` layer.
* **Streaming:** Uploads use *client-streaming* and downloads use *server-streaming* with chunk sizes set by `GRPC_CHUNK_SIZE` (maximum upload limit is `20MB`).
* **Atomic S3 Rollback:** If saving metadata to PostgreSQL fails after uploading to VersityGW succeeds, the object in S3 is automatically deleted.

---

## Tech Stack

* **Language & Framework:** Go 1.23, `go.uber.org/fx` (Dependency Injection & `fx.Lifecycle` for *graceful shutdown*), `go.uber.org/zap` (*structured logging*)
* **gRPC:** `google.golang.org/grpc`, Protobuf v3 (`proto/image/v1/image.proto`)
* **Minimal HTTP Engine:** Custom package `internal/engine` wrapping `gin.New()` inside `RequestHandler{Gin *gin.Engine}` **without Elastic APM**
* **Metadata Database:** PostgreSQL (`raqimetry-postgres:5432`, host `127.0.0.1:5433`) via `pgxpool` (`MaxConns: 15`, `MinConns: 2`, `MaxConnLifetime: 30m`) on the `media` schema
* **Object Storage:** Versity S3 Gateway (`raqimetry-versitygw:7070`) in **POSIX** backend mode mounted to the Docker volume `raqimetry-versitygw-data` (`/data`)
* **Database Migrations:** Golang CLI (`cmd/migrate/main.go`) powered by `golang-migrate/migrate/v4`

---

## Directory Structure

```text
api/image/
├── cmd/
│   ├── main.go                       # Uber fx entrypoint (HTTP health check + gRPC server)
│   └── migrate/main.go               # Media schema migration CLI
├── internal/
│   ├── config/                       # Env loader & EnvSnapshot (IsProd, AccessControlAllowOrigin)
│   ├── database/postgres.go          # pgxpool + fx.Lifecycle ping/close
│   ├── engine/engine.go              # Custom Gin engine (no APM) + default middleware
│   ├── handler/
│   │   ├── grpc/image_handler.go     # ImageService gRPC server implementation
│   │   └── rest/                     # Minimal REST health check
│   ├── logger/                       # Zap logger wrapper
│   ├── repository/file_repository.go # CRUD queries for media.files table
│   ├── service/file_service.go       # Size/type validation, S3 + DB orchestration
│   └── storage/s3.go                 # S3 client (AWS SDK v2 for VersityGW)
├── migrations/                       # SQL migration files (media schema & media.files table)
├── model/
│   ├── constant/                     # Local constants (APP_NAME, ERR_MESSAGE_RESULT, PANIC_TITLE, MAX_UPLOAD_SIZE, GRPC_CHUNK_SIZE, FILE_TYPE_*)
│   └── dto/                          # FileRecord struct
├── proto/image/v1/                   # image.proto contract & generated files (*.pb.go)
├── Dockerfile
├── docker-compose.yml                # raqimetry-image + raqimetry-versitygw services (network: raqimetry-net)
└── go.mod
```

---

## Key Implementation Details

### 1. Custom HTTP Engine (`internal/engine/engine.go`)
Wraps `gin.New()` without Elastic APM with the following default middleware order:
1. `RecoveryMiddleware(log)` — catches panics, logs them (`endpoint`, `panic`), and returns HTTP `500` JSON with `constant.ERR_MESSAGE_RESULT`.
2. `SecurityHeaderMiddleware(envSnap)` — enabled when `IsProd` is true (`Content-Type`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: SAMEORIGIN`, `Strict-Transport-Security`, `Cache-Control: no-store`, `Pragma: no-cache`).
3. `CORSMiddleware(envSnap)` — strict in `IsProd` using `AccessControlAllowOrigin`, open (`*`) in non-prod (`POST,HEAD,PATCH,OPTIONS,GET,PUT`).
4. `OptionsShortCircuitMiddleware()` — immediately responds with HTTP `200 OK` for `OPTIONS` requests.
5. `RegisterPprof(envSnap, engine)` — `/debug/pprof/*` endpoints are only active when `!IsProd`.
6. `NoRoute` returns HTTP `404` JSON (`"message": "Page not found", "code": 404`) and `SetTrustedProxies(nil)`.
7. Base health check routes: `GET /raqimetry-image` and `GET /raqimetry-image/`.

### 2. gRPC Contract (`image.v1.ImageService`)
| RPC Method | Type | Description |
| :--- | :--- | :--- |
| `UploadFile` | Client-streaming | Receives a `Meta` message followed by `Chunk` bytes (max `20MB`). Stores the object in VersityGW with key `<file_type>/<uuid><ext>`, then saves metadata to `media.files`. |
| `DownloadFile` | Server-streaming | Sends a `Meta` message followed by `Chunk` bytes sized by `constant.GRPC_CHUNK_SIZE`. |
| `GetFileMetadata` | Unary | Retrieves file metadata by `id` (UUID). |
| `CheckFileExists` | Unary | Checks if a file exists in `media.files` (returns `bool exists`). |
| `DeleteFile` | Unary | Deletes the physical object in VersityGW, then removes the metadata from `media.files`. |

### 3. Database Schema (`media.files`)
Stores metadata for all assets managed by this service with columns: `id`, `bucket`, `object_key`, `original_name`, `mime_type`, `file_type` (`image`, `document_pdf`, or `other`), `size_bytes`, `is_public`, `uploaded_by`, and `created_at`.

---

## Prerequisites & Setup

1. **External Docker Network & Database:** Ensure the `raqimetry-net` network and `raqimetry-postgres` container are running.
2. **Environment File:** The service reads its environment file from the separate `env` repository (`../../env/api-image.env`). Ensure this file exists and includes variables for the app, PostgreSQL connection (`raqimetry-postgres:5432`), S3 connection (`raqimetry-versitygw:7070`), and VersityGW root credentials (`ROOT_ACCESS_KEY` & `ROOT_SECRET_KEY`).

---

## How to Run

### 1. Generate Protobuf Code (if `image.proto` changes)
```bash
protoc --go_out=. --go_opt=paths=source_relative \
  --go-grpc_out=. --go-grpc_opt=paths=source_relative \
  proto/image/v1/image.proto
```

### 2. Run Database Migrations (from WSL2)
Override `DB_HOST` and `DB_PORT` to the host PostgreSQL port (`127.0.0.1:5433`) when running from outside the container:
```bash
DB_HOST=127.0.0.1 DB_PORT=5433 go run cmd/migrate/main.go -action=up
```
Check migration version or rollback:
```bash
DB_HOST=127.0.0.1 DB_PORT=5433 go run cmd/migrate/main.go -action=version
DB_HOST=127.0.0.1 DB_PORT=5433 go run cmd/migrate/main.go -action=down
```

### 3. Build & Run Containers
```bash
docker compose up -d --build
```

---

## Testing & Verification

### 1. REST API Health Check
```bash
curl -s [http://127.0.0.1:8082/raqimetry-image](http://127.0.0.1:8082/raqimetry-image) | jq
```

### 2. Check gRPC Service Reflection (`grpcurl`)
```bash
docker run --rm --network host fullstorydev/grpcurl -plaintext \
  127.0.0.1:50052 list image.v1.ImageService
```
Expected output:
```text
image.v1.ImageService.CheckFileExists
image.v1.ImageService.DeleteFile
image.v1.ImageService.DownloadFile
image.v1.ImageService.GetFileMetadata
image.v1.ImageService.UploadFile
```

### 3. Test `CheckFileExists` RPC
```bash
docker run --rm --network host fullstorydev/grpcurl -plaintext -emit-defaults \
  -d '{"id":"00000000-0000-0000-0000-000000000001"}' \
  127.0.0.1:50052 image.v1.ImageService/CheckFileExists
```
*(The `-emit-defaults` flag ensures `false` fields are still displayed by the protobuf v3 serializer.)*

### 4. Inspect Files in VersityGW (POSIX) & PostgreSQL Metadata
```bash
# List buckets & directory contents inside the versitygw container
docker exec -it raqimetry-versitygw ls -la /data
docker exec -it raqimetry-versitygw find /data -maxdepth 4 -ls

# Cross-check metadata in PostgreSQL
docker exec -it raqimetry-postgres psql -U postgres -d raqimetry -c \
  "SELECT id, bucket, object_key, original_name, mime_type, size_bytes, created_at FROM media.files ORDER BY created_at DESC LIMIT 10;"
```