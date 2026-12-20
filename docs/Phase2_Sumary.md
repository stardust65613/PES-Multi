# Phase 2 – Authentication and Vault

**Project:** Personal Encrypted Storage (PES)  
**Phase:** 2 – Authentication and Vault  
**Status:** Completed  
**Version:** 1.0

---

## 1. Overview

Phase 2 triển khai hệ thống xác thực người dùng và quản lý Vault – thành phần chịu trách nhiệm quản lý Master Key trong bộ nhớ của backend.

Mục tiêu chính:

- Khởi tạo tài khoản quản trị đầu tiên.
- Xác thực người dùng bằng Argon2id.
- Quản lý Master Key và mã hóa khóa bằng AES-256-GCM.
- Hỗ trợ Recovery Key để khôi phục quyền truy cập Vault.
- Quản lý phiên đăng nhập (Session).
- Kiểm soát trạng thái LOCKED và UNLOCKED của Vault.
- Bảo vệ API bằng Session Middleware và CSRF.
- Giới hạn số lần đăng nhập và khôi phục tài khoản.
- Đảm bảo tính toàn vẹn dữ liệu khi cập nhật thông tin xác thực.

Phase này hoàn thành nền tảng bảo mật cần thiết trước khi triển khai Encryption Engine ở Phase 3.

## 2. Architecture

### 2.1. Component overview

Hệ thống được tổ chức theo các thành phần:

| Component | Responsibility |
|---|---|
| HTTP Handler | Tiếp nhận và xử lý các yêu cầu Setup, Login, Logout, Me, Recovery |
| Auth Service | Xử lý nghiệp vụ xác thực, tạo session và recovery |
| Auth Repository | Truy xuất và cập nhật dữ liệu trong SQLite |
| Crypto | Cung cấp các hàm KDF, hashing, wrapping và encryption |
| Vault Manager | Quản lý Master Key và trạng thái Vault |
| Middleware | Kiểm tra Session, trạng thái Vault và CSRF |
| Rate Limiter | Giới hạn số lần thực hiện các thao tác nhạy cảm |

### 2.2. Architecture diagram

```text
                    Browser / Client
                           |
                           | HTTPS
                           v
                  Caddy Reverse Proxy
                           |
                           v
                    Go HTTP Server
                           |
             +-------------+-------------+
             |             |             |
             v             v             v
         Handlers      Middleware    Rate Limiters
             |             |
             v             v
         Auth Service   Session / CSRF
             |
       +-----+-------------------+
       |                         |
       v                         v
  Auth Repository              Crypto
       |                         |
       v                         |
    SQLite                      |
       |                         |
       +-------------------------+
                 |
                 v
            Vault Manager
                 |
                 v
          Master Key (RAM)
```

### 2.3. Security design decisions

#### Password hashing

- Sử dụng Argon2id để tạo password hash.
- Mỗi tài khoản có password salt riêng.
- Salt được tạo ngẫu nhiên.
- Không lưu mật khẩu dạng plaintext.

#### Master Key protection

- Master Key được tạo ngẫu nhiên với độ dài 32 bytes.
- Master Key được mã hóa bằng AES-256-GCM trước khi lưu vào database.
- KEK (Key Encryption Key) được dẫn xuất từ mật khẩu thông qua Argon2id.
- Password salt và KEK derivation salt được quản lý độc lập.
- Master Key chỉ được giữ trong bộ nhớ khi Vault ở trạng thái UNLOCKED.

#### Session security

- Session token được tạo ngẫu nhiên.
- Database chỉ lưu SHA-256 hash của session token.
- Session có thời hạn cố định 24 giờ.
- Cookie có các thuộc tính:
  - HttpOnly
  - Secure
  - SameSite=Strict
  - Path=/
- Password change và Recovery thu hồi các session hiện có.

#### Vault security

- Vault có hai trạng thái: LOCKED và UNLOCKED.
- Idle timeout mặc định: 15 phút.
- Khi không còn session hợp lệ, Vault được khóa.
- Khi backend khởi động lại, Vault bắt đầu ở trạng thái LOCKED và các session cũ bị thu hồi.

## 3. Source Code Structure

Các thành phần chính được triển khai trong `backend/internal/`.

```text
backend/
├── cmd/
│   └── server/
│       └── main.go
│
├── internal/
│   ├── auth/
│   │   ├── repository.go
│   │   ├── service.go
│   │   ├── session.go
│   │   ├── service_test.go
│   │   └── recovery_integration_test.go
│   │
│   ├── config/
│   │   └── config.go
│   │
│   ├── crypto/
│   │   ├── random.go
│   │   ├── kdf.go
│   │   ├── password.go
│   │   ├── aead.go
│   │   ├── master_key.go
│   │   └── recovery.go
│   │
│   ├── database/
│   │   ├── sqlite.go
│   │   ├── migrations.go
│   │   └── migrations/
│   │       ├── 001_*.sql
│   │       ├── 002_*.sql
│   │       └── 003_recovery_kdf.sql
│   │
│   ├── handler/
│   │   ├── health.go
│   │   ├── setup.go
│   │   ├── auth.go
│   │   ├── login_rate_limit.go
│   │   ├── recovery_rate_limit.go
│   │   ├── recovery_test.go
│   │   └── setup_test.go
│   │
│   ├── middleware/
│   │   ├── session.go
│   │   └── csrf.go
│   │
│   └── vault/
│       └── manager.go
│
└── go.mod
```

### 3.1. Auth package

**`repository.go`**

Chịu trách nhiệm giao tiếp với SQLite:

- Tạo tài khoản admin đầu tiên.
- Truy vấn user và Vault metadata.
- Tạo và kiểm tra session.
- Thu hồi session.
- Đếm session còn hiệu lực.
- Cập nhật hoạt động của session.
- Cập nhật thông tin xác thực sau Recovery.

**`service.go`**

Triển khai nghiệp vụ khởi tạo hệ thống:

- Kiểm tra trạng thái khởi tạo.
- Tạo password hash.
- Tạo Master Key.
- Dẫn xuất KEK.
- Wrap Master Key.
- Tạo Recovery Key.
- Lưu thông tin ban đầu vào database.

**`session.go`**

Triển khai nghiệp vụ:

- Login.
- Logout.
- GetMe.
- Recover.
- Quản lý session và trạng thái Vault.

### 3.2. Crypto package

| File | Responsibility |
|---|---|
| `random.go` | Tạo dữ liệu ngẫu nhiên và salt |
| `kdf.go` | Argon2id key derivation |
| `password.go` | Hash và verify password |
| `aead.go` | AES-256-GCM encryption/decryption |
| `master_key.go` | Wrap và unwrap Master Key |
| `recovery.go` | Tạo Recovery Key và khôi phục Master Key |

### 3.3. Vault package

**`manager.go`** quản lý:

- Trạng thái Vault.
- Master Key trong bộ nhớ.
- Unlock và Lock.
- Theo dõi hoạt động.
- Kiểm tra idle timeout.
- Trả về bản sao Master Key cho thành phần nội bộ cần sử dụng.

### 3.4. Middleware package

**`session.go`**

- Đọc session cookie.
- Hash token và kiểm tra session trong database.
- Kiểm tra user.
- Cập nhật session activity.
- Kiểm tra idle timeout của Vault.
- Cung cấp thông tin user và session cho handler.

**`csrf.go`**

- Bảo vệ các request thay đổi trạng thái.
- Kiểm tra nguồn request theo cấu hình ứng dụng.
- Ngăn các request không đáp ứng yêu cầu CSRF.

## 4. Database Design

Phase 2 sử dụng SQLite.

Các bảng chính:

### 4.1. users

Lưu thông tin tài khoản.

| Field | Description |
|---|---|
| id | User ID |
| username | Username |
| password_hash | Argon2id password hash |
| password_salt | Salt dùng cho password hashing |
| created_at | Thời điểm tạo |
| updated_at | Thời điểm cập nhật |

### 4.2. vault_metadata

Lưu metadata cần thiết để bảo vệ Master Key.

Các trường chính:

- `encrypted_master_key`
- `master_key_nonce`
- `kdf_algorithm`
- `kdf_salt`
- `kdf_memory`
- `kdf_iterations`
- `kdf_parallelism`
- `key_version`
- `recovery_ciphertext`
- `recovery_nonce`
- `recovery_salt`
- `recovery_kdf_memory`
- `recovery_kdf_iterations`
- `recovery_kdf_parallelism`

Master Key không được lưu trực tiếp dưới dạng plaintext.

### 4.3. sessions

Lưu thông tin các phiên đăng nhập.

| Field | Description |
|---|---|
| id | Session ID |
| user_id | User sở hữu session |
| token_hash | SHA-256 hash của session token |
| expires_at | Thời điểm hết hạn |
| created_at | Thời điểm tạo |
| last_activity_at | Hoạt động gần nhất |
| revoked_at | Thời điểm thu hồi, nếu có |

### 4.4. Database migrations

Database schema được quản lý bằng migration.

Các migration được nhúng vào binary thông qua `go:embed` và thực thi theo thứ tự trong transaction riêng.

Migration `003_recovery_kdf.sql` bổ sung các tham số Argon2id dành riêng cho Recovery Key.

## 5. Authentication and Vault Flows

### 5.1. Initial Setup Flow

Mục đích: Khởi tạo tài khoản quản trị đầu tiên và tạo Vault metadata.

```text
          Client
             |
             | POST /api/setup
             v
        Setup Handler
             |
             v
        Auth Service
             |
             +---- Check initialized
             |
             +---- Generate password salt
             |
             +---- Hash password (Argon2id)
             |
             +---- Generate KEK salt
             |
             +---- Derive KEK
             |
             +---- Generate Master Key
             |
             +---- Wrap Master Key
             |
             +---- Generate Recovery Key
             |
             +---- Wrap Master Key for Recovery
             |
             v
       Auth Repository
             |
             v
           SQLite
             |
             v
       Return Recovery Key
```

Các bước:

1. Client gửi username và password.
2. Backend kiểm tra hệ thống đã được khởi tạo hay chưa.
3. Tạo password salt và password hash.
4. Tạo KEK derivation salt riêng.
5. Dẫn xuất KEK bằng Argon2id.
6. Tạo Master Key ngẫu nhiên 32 bytes.
7. Wrap Master Key bằng KEK sử dụng AES-256-GCM.
8. Tạo Recovery Key.
9. Dùng Recovery Key để wrap cùng Master Key.
10. Lưu admin và Vault metadata vào SQLite trong transaction.
11. Trả Recovery Key cho client để người dùng lưu lại.

Sau khi khởi tạo thành công, endpoint Setup không được phép tạo thêm tài khoản admin đầu tiên.

Vault bắt đầu ở trạng thái LOCKED.

### 5.2. Login Flow

Mục đích: Xác thực người dùng và mở khóa Vault.

```text
          Client
             |
             | POST /api/auth/login
             v
         Auth Handler
             |
             v
         Auth Service
             |
             +---- Get user
             |
             +---- Verify password
             |       (Argon2id)
             |
             +---- Get Vault metadata
             |
             +---- Derive KEK
             |
             +---- Unwrap Master Key
             |
             +---- Generate Session Token
             |
             +---- Hash Session Token
             |
             v
       Auth Repository
             |
             +---- Create session
             |
             v
        Vault Manager
             |
             +---- Unlock(Master Key)
             |
             v
        Return Session Cookie
```

Các bước:

1. Client gửi username và password.
2. Backend truy vấn user.
3. Verify password bằng Argon2id.
4. Truy vấn Vault metadata.
5. Dẫn xuất KEK từ password và KDF salt đã lưu.
6. Unwrap Master Key bằng AES-256-GCM.
7. Tạo session token ngẫu nhiên.
8. Hash token bằng SHA-256 và lưu hash vào database.
9. Unlock Vault bằng Master Key.
10. Trả session cookie cho client.

Nếu password verification hoặc unwrap Master Key thất bại, quá trình login không tạo session hợp lệ.

Session token không được trả về trong JSON response.

### 5.3. Authenticated Request Flow

Mục đích: Kiểm tra quyền truy cập trước khi xử lý API yêu cầu xác thực.

```text
           Client
              |
              | Request + Session Cookie
              v
       Session Middleware
              |
              +---- Read Cookie
              |
              +---- Hash Token
              |
              +---- Get Active Session
              |
              +---- Validate Expiry
              |
              +---- Get User
              |
              +---- Update Activity
              |
              +---- Check Vault Idle Timeout
              |
              v
         API Handler
              |
              +---- RequireVault
              |
              +---- Process Request
```

Các bước:

1. Middleware đọc session cookie.
2. Hash token.
3. Kiểm tra session có tồn tại, còn hạn và chưa bị thu hồi.
4. Truy vấn user tương ứng.
5. Cập nhật thời gian hoạt động.
6. Kiểm tra idle timeout của Vault.
7. Nếu API yêu cầu Vault, kiểm tra trạng thái UNLOCKED.
8. Chỉ tiếp tục xử lý khi các điều kiện được đáp ứng.

Các trạng thái phản hồi chính:

| Condition | HTTP Status |
|---|---|
| Không có session hợp lệ | 401 Unauthorized |
| Session không hợp lệ hoặc đã bị thu hồi | 401 Unauthorized |
| Vault đang LOCKED | 423 Locked |
| Lỗi nội bộ | 500 Internal Server Error |

### 5.4. Logout Flow

PES sử dụng mô hình **Independent Sessions + Shared Vault**.

Mỗi thiết bị có một session độc lập, nhưng cùng sử dụng một Vault.

```text
           Client
              |
              | POST /api/auth/logout
              v
         Auth Handler
              |
              v
         Auth Service
              |
              +---- Revoke current session
              |
              +---- Count active sessions
              |
              +---- If count == 0
              |         |
              |         v
              |      Lock Vault
              |
              v
        Clear Session Cookie
              |
              v
          HTTP 204
```

Quy tắc:

- Logout trên laptop chỉ thu hồi session của laptop.
- Session trên điện thoại vẫn còn hiệu lực.
- Nếu vẫn còn session hợp lệ, Vault tiếp tục UNLOCKED.
- Nếu không còn session hợp lệ, Vault chuyển sang LOCKED.
- Cookie của thiết bị hiện tại được xóa.

### 5.5. Shared Vault Activity Flow

Các session độc lập cùng chia sẻ một Vault.

Ví dụ:

```text
       Laptop Session       Phone Session
              |                  |
              |                  |
              +--------+---------+
                       |
                       v
                  Shared Vault
                       |
                +------+------+
                |             |
             UNLOCKED       LOCKED
                |
                v
          Shared Activity
                |
                v
          Idle Timeout
             (15 min)
                |
                v
               LOCK
```

Quy tắc:

- Một session hợp lệ có hoạt động sẽ cập nhật shared Vault activity.
- Vault được khóa khi không còn session hợp lệ.
- Vault được khóa khi vượt quá idle timeout.
- Session có thể vẫn còn hiệu lực sau khi Vault bị khóa do idle timeout.
- Backend restart khiến Vault LOCKED và thu hồi các session cũ.

### 5.6. Recovery Flow

Mục đích: Khôi phục quyền truy cập bằng Recovery Key mà không tạo Master Key mới.

```text
             Client
                |
                | POST /api/auth/recovery
                v
          Recovery Handler
                |
                v
           Auth Service
                |
                +---- Get user
                |
                +---- Get Vault metadata
                |
                +---- Derive Recovery KEK
                |
                +---- Recover Master Key
                |
                +---- Hash new password
                |
                +---- Generate new KDF salt
                |
                +---- Derive new KEK
                |
                +---- Re-wrap same Master Key
                |
                v
          Auth Repository
                |
                +---- Update password
                |
                +---- Update Vault metadata
                |
                +---- Revoke all sessions
                |
                +---- Commit transaction
                |
                v
           Vault Manager
                |
                +---- Lock Vault
                |
                v
          Return Success
```

Các bước:

1. Client gửi username, Recovery Key và password mới.
2. Backend truy vấn user và Vault metadata.
3. Dẫn xuất Recovery KEK bằng Argon2id.
4. Recover Master Key từ recovery ciphertext.
5. Hash password mới.
6. Tạo KEK salt mới.
7. Dẫn xuất KEK mới.
8. Wrap lại chính Master Key cũ bằng KEK mới.
9. Cập nhật password hash, password salt và Vault metadata.
10. Thu hồi tất cả session đang hoạt động.
11. Commit transaction.
12. Khóa Vault.

**Quan trọng:** Recovery không tạo Master Key mới. Master Key được khôi phục từ dữ liệu đã mã hóa và được wrap lại bằng KEK mới.

Recovery metadata được giữ nguyên trong implementation hiện tại, vì vậy Recovery Key hiện tại vẫn có thể sử dụng lại.

### 5.7. Server Restart Flow

Khi backend khởi động:

```text
          Backend Startup
                 |
                 v
          Connect SQLite
                 |
                 v
          Run Migrations
                 |
                 v
          Revoke All Sessions
                 |
                 v
          Initialize Vault
                 |
                 v
          Vault = LOCKED
                 |
                 v
          Start HTTP Server
```

Quy tắc:

- Không khôi phục Master Key từ bộ nhớ cũ.
- Không giữ trạng thái UNLOCKED sau restart.
- Các session trước restart bị thu hồi.
- Người dùng cần đăng nhập lại để mở khóa Vault.

## 6. Cryptographic Parameters

Các tham số Argon2id mặc định:

| Parameter | Value |
|---|---:|
| Algorithm | Argon2id |
| Memory | 65536 KiB |
| Iterations | 3 |
| Parallelism | 4 |
| Output length | 32 bytes |

Các giới hạn validation được triển khai:

| Parameter | Constraint |
|---|---|
| Memory | 8 × parallelism đến 256 × 1024 KiB |
| Iterations | 1–10 |
| Parallelism | 1–16 |
| Key length | 32 bytes |

Các thông số chính khác:

| Item | Value |
|---|---|
| Master Key | 32 bytes |
| Recovery Key | 32 random bytes, Base32 without padding |
| Session token | 32 random bytes, Base64 URL-safe without padding |
| Session lifetime | 24 hours |
| Vault idle timeout | 15 minutes |
| Encryption algorithm | AES-256-GCM |
| Session token storage | SHA-256 hash |

## 7. API Endpoints

Các endpoint chính được triển khai trong Phase 2:

| Method | Endpoint | Authentication | Purpose |
|---|---|---|---|
| POST | `/api/setup` | Public, initialization-only | Khởi tạo admin và Vault |
| POST | `/api/auth/login` | Public | Đăng nhập |
| POST | `/api/auth/logout` | Session | Đăng xuất session hiện tại |
| GET | `/api/auth/me` | Session | Lấy thông tin user hiện tại |
| POST | `/api/auth/recovery` | Public, rate-limited | Khôi phục bằng Recovery Key |

Các API thay đổi trạng thái được bảo vệ bởi CSRF middleware theo cấu hình router.

## 8. Rate Limiting

Login và Recovery sử dụng limiter riêng.

Các giới hạn hiện tại:

| Scope | Limit |
|---|---|
| IP | 10 requests / minute |
| IP + Username | 5 requests / 15 minutes |

Đặc điểm:

- Identity key được tạo từ IP và username đã chuẩn hóa.
- Username không được lưu trực tiếp làm limiter key.
- Các bucket hết hạn được dọn dẹp trong quá trình kiểm tra.
- Không lưu Recovery Key trong rate limiter.

## 9. Testing and Verification

### 9.1. Unit Tests

Các package đã có kiểm thử:

- `internal/auth`
- `internal/crypto`
- `internal/handler`
- `internal/middleware`
- `internal/vault`

Các nội dung kiểm thử bao gồm:

- Password hashing và verification.
- AES-256-GCM.
- Master Key wrapping và unwrapping.
- Recovery Key.
- Session validation.
- Logout.
- Vault state và idle timeout.
- CSRF.
- Login và Recovery rate limiting.
- Recovery handler validation.
- Middleware authentication.

### 9.2. Integration Tests

Recovery integration test sử dụng SQLite thực tế và migration thật.

Các trường hợp đã kiểm tra:

- Setup thành công.
- Login nhiều session.
- Recovery Key không hợp lệ không làm thay đổi dữ liệu.
- Recovery thành công.
- Vault bị khóa sau Recovery.
- Các session cũ bị thu hồi.
- Password cũ không còn sử dụng được.
- Password mới đăng nhập thành công.
- Master Key sau Recovery không thay đổi.
- Recovery metadata được giữ nguyên.

### 9.3. Transaction Rollback Tests

Hai integration test bổ sung sử dụng SQLite trigger để mô phỏng lỗi trong transaction.

| Test | Expected Result | Result |
|---|---|---|
| `TestUpdateCredentialsAfterRecoveryRollbackOnVaultUpdateFailure` | Rollback password update nếu Vault metadata update thất bại | PASS |
| `TestUpdateCredentialsAfterRecoveryRollbackOnSessionRevokeFailure` | Rollback toàn bộ nếu session revoke thất bại | PASS |

Các kiểm tra xác nhận:

- Password hash không thay đổi khi transaction thất bại.
- Password salt không thay đổi.
- Master Key ciphertext không thay đổi.
- Master Key nonce không thay đổi.
- KDF salt không thay đổi.
- Session vẫn còn hiệu lực nếu transaction rollback.

### 9.4. Final Verification

Các lệnh kiểm tra cuối Phase 2:

```bash
go test ./...
go vet ./...
go build ./cmd/server
```

Kết quả thực tế:

```text
?       pes/backend/cmd/server  [no test files]
ok      pes/backend/internal/auth
?       pes/backend/internal/config [no test files]
ok      pes/backend/internal/crypto (cached)
?       pes/backend/internal/database [no test files]
ok      pes/backend/internal/handler (cached)
ok      pes/backend/internal/middleware (cached)
ok      pes/backend/internal/vault (cached)
```

`go vet ./...` và `go build ./cmd/server` hoàn thành mà không báo lỗi.

**Overall result: PASS**

## 10. Known Limitations and Future Improvements

Phase 2 hoàn thành phạm vi MVP, nhưng vẫn còn một số nội dung có thể cải thiện:

1. Chưa có endpoint Unlock riêng khi session vẫn còn hiệu lực nhưng Vault đã bị khóa do idle timeout.
2. Recovery Key chưa được rotate sau Recovery.
3. Chưa có kiểm thử concurrency chuyên sâu cho nhiều session và các thao tác Vault đồng thời.
4. Chưa có security audit độc lập.
5. Việc xóa key material trong bộ nhớ chỉ là best-effort, không thể đảm bảo tuyệt đối việc xóa khỏi mọi bản sao trong runtime.

Các nội dung này cần được xem xét trong những phase tiếp theo.

## 11. Phase 2 Completion Criteria

| Requirement | Status |
|---|---|
| Initial admin setup | Completed |
| Argon2id password hashing | Completed |
| Master Key generation | Completed |
| Master Key wrapping | Completed |
| Recovery Key generation | Completed |
| Login / Logout | Completed |
| Session management | Completed |
| Independent Sessions + Shared Vault | Completed |
| Vault LOCKED / UNLOCKED | Completed |
| Idle timeout | Completed |
| Restart session revocation | Completed |
| CSRF protection | Completed |
| Login rate limiting | Completed |
| Recovery rate limiting | Completed |
| Recovery API | Completed |
| SQLite integration tests | Passed |
| Transaction rollback tests | Passed |
| Full backend tests | Passed |
| Go vet | Passed |
| Backend build | Passed |

## 12. Conclusion

Phase 2 – Authentication and Vault đã hoàn thành phạm vi MVP.

Hệ thống hiện có cơ chế xác thực người dùng, quản lý session độc lập, quản lý trạng thái Vault dùng chung, bảo vệ Master Key bằng Argon2id và AES-256-GCM, cùng khả năng Recovery thông qua Recovery Key.

Các kiểm thử unit, integration và transaction rollback đều đạt yêu cầu. Toàn bộ backend vượt qua `go test ./...`, `go vet ./...` và `go build ./cmd/server`.

Đây là nền tảng để chuyển sang **Phase 3 – Encryption Engine**, tập trung vào mã hóa file bằng DEK, AES-256-GCM, chunked encryption, streaming decryption và integrity verification.