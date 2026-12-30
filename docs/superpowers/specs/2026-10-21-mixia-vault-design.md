# mixia-vault 技术设计

- 状态：待评审
- 日期：2026-10-21
- 需求依据：`docs/SRC.md`（V0.01-r1）
- 目标版本：V0.01 MVP

## 1. 背景与目标

mixia-vault（密匣）是上架绿联应用中心的 NAS 原生密码管理器。V0.01 要在一个 `.upk` 内交付 Go 后端与 Vue 前端，实现：

- 多用户、各自独立的 KDBX 密码库；
- KeePass 兼容的创建、打开、保存、锁定；
- 分组与条目 CRUD、搜索、密码生成；
- 原子备份、导出加密库；
- 与绿联系统登录、网关代理、PC 客户端兼容。

### 非目标（V0.01 明确不做）

云同步、WebDAV、密钥文件、YubiKey、数据库共享、附件、自动填充、独立桌面程序、CLI/TUI、TV 端、审计日志、多版本备份链。移动端通过绿联云手机客户端以 `open_type: inner` 打开同一 Web 应用（`supports` 含 `app`，前端已做 ≤720px 响应式适配）。

## 2. 产品形态与运行约束

| 项目 | 约束 |
|---|---|
| 交付物 | 每个架构一个 `.upk`（amd64、arm64），内含 Go 可执行文件与 Web 前端 |
| 后端 | Linux 可执行文件，位于 `rootfs_{amd64,arm64}/bin/` |
| 前端 | 构建产物位于 `rootfs_common/www/`，`inner` 模式下由系统 Web 服务器托管 |
| 访问入口 | 浏览器中的 UGOS Pro 桌面、绿联云 PC 客户端（Windows/macOS/鸿蒙 PC） |
| 身份 | 系统网关注入 `Ugreen-User-ID` / `Ugreen-User-Name` / `Ugreen-User-Type`；前端用 `getThirdToken` 取 `Ugreen-Ttk` |
| 端口 | 固定 `31573`，系统启动时探测；停止时发 `SIGTERM`，10 秒后 `SIGKILL` |
| 工作目录 | 系统将进程工作目录设为应用 `data` 目录 |
| 可写目录 | `UGAPP_DATA_DIR`、`UGAPP_LOG_DIR`、`UGAPP_CACHE_DIR`；安装目录只读 |

## 3. 架构总览

```
浏览器 / 绿联云 PC 客户端
        │  UGOS 网关：getThirdToken → Ugreen-Ttk
        │  鉴权通过后注入 Ugreen-User-* 请求头
        ▼
系统 Web 服务器 ──> rootfs_common/www（Vue SPA）
系统网关 /api/v1/* ──> Go 后端 127.0.0.1:31573
                         │
                         ├─ httpapi：身份、CSRF、限速、响应头
                         ├─ session：每用户解锁态、空闲锁定、串行化
                         ├─ vault：gokeepasslib 封装、原子保存
                         ├─ users：用户目录与路径校验
                         └─ secure：敏感字节覆写、日志脱敏
                                   │
                                   ▼
                UGAPP_DATA_DIR/
                  ├─ settings.json            （空闲超时等应用设置）
                  └─ users/<sha256(uid)>/
                       ├─ vault.kdbx
                       ├─ vault.kdbx.bak
                       └─ vault.kdbx.corrupt  （仅在执行过备份恢复后出现）
```

### 3.1 进程模型

- 单进程、多用户共享。
- 每个用户一份内存中的解锁库；同一用户的所有会话共享同一份状态。
- 进程启动时不做全量扫描，按请求惰性加载用户目录。
- `SIGTERM` 时停止接收新请求，锁定所有用户，10 秒内退出。

## 4. 技术选型

| 领域 | 选择 | 理由 |
|---|---|---|
| 语言 | Go 1.25+ | 官方支持的原生应用语言；单一静态二进制，便于交叉编译；gokeepasslib v3.7.0 要求 Go 1.25.0 |
| HTTP | 标准库 `net/http`（Go 1.22+ 路由模式） | 需求简单，避免引入框架 |
| KDBX | `github.com/tobischo/gokeepasslib/v3` v3.7.0 | 纯 Go 读写 KDBX 4.0/4.1，支持 Argon2d、AES-256/ChaCha20；**不支持 Argon2id** |
| 日志 | 标准库 `log/slog` | 结构化、易脱敏 |
| UUID | KDBX 内建 `[16]byte` + `crypto/rand` | 不额外引入依赖 |
| 前端 | Vue 3 + Vite + TypeScript | 官方示例支持；表单/列表类界面效率高 |
| 路由 | Vue Router，hash 模式，`base: './'` | 规避网关子路径与刷新重写问题 |
| 状态 | Pinia | 只保存在内存，不做持久化 |
| 测试 | Go `testing`、Vitest、Playwright | 单元/集成/E2E 分层 |

不引入 `chacha20poly1305`：KDBX4 的 ChaCha20 是流加密，完整性由 HMAC-SHA256 分块提供，不是 AEAD；Argon2 由 gokeepasslib 封装。

V0.01 仅承诺 Argon2d。打开使用 Argon2id 的库时，必须在派生前识别 KDF UUID 并返回 `E_UNSUPPORTED_KDF`，不得误报“主密码错误”。Argon2id 放到 V0.02，通过扩展 gokeepasslib 或替换实现支持。

## 5. 模块与目录

```
cmd/mixiavault/           入口、参数、信号处理
internal/httpapi/         路由、中间件、handler、DTO
internal/session/         解锁态注册表、空闲锁定、每用户互斥
internal/vault/           VaultService 接口、gokeepasslib 适配、原子保存
internal/users/           uid 哈希、目录创建、路径校验
internal/secure/          敏感 []byte 覆写、日志脱敏、密码生成
web/                      Vue 3 + Vite + TypeScript
rootfs_amd64/bin/         交叉编译后端
rootfs_arm64/bin/
rootfs_common/www/        前端构建产物
```

### 5.1 `cmd/mixiavault`

- 监听地址固定 `127.0.0.1:31573`，不提供任何调试或开发用身份开关。
- 从环境变量读取 `UGAPP_DATA_DIR`、`UGAPP_LOG_DIR`、`IDLE_TIMEOUT_SECONDS`（仅作初值，运行期以 `settings.json` 为准）、`COOKIE_SECURE`。
- HTTP 服务设置 `ReadHeaderTimeout`、`ReadTimeout`、`WriteTimeout`、`IdleTimeout`；每个请求生成 request ID 并写入 `X-Request-ID` 响应头。
- 处理 `SIGTERM`/`SIGINT`：调用 `session.Manager.LockAll()`，关闭 HTTP 服务；最多等待 9 秒，KDF/保存不可中断时强制退出。保存使用原子写，不会留下半写文件。
- `launcher/` 以 Go 1.23 构建的启动器先清除宿主注入的 `GODEBUG`，再 exec 真正的后端 `mixiavault-bin`（UGOS 沙箱未挂载 `/bin`，不能用 shell 脚本）。

### 5.2 `internal/httpapi`

- 中间件顺序：panic 恢复 → request ID → 请求体上限 → 安全响应头 → 身份解析 → CSRF。
- 身份解析：
  - 要求 `RemoteAddr` 为回环地址；`Ugreen-User-ID` 必须恰好出现一次且非空；身份头出现多次或为空直接 403（fail closed）；
  - **不存在任何调试用身份头（如 `X-Debug-User-ID`）或环境变量后门**，身份只来自网关头。
- CSRF：所有非 GET/HEAD 请求必须携带 `X-CSRF-Token`，且令牌必须是本服务签发给当前用户的（见 9.2）；用户 A 的令牌对用户 B 一律无效。Cookie 名按用户区分：`mixia_csrf_<sha256(uid) 前 8 位十六进制>`。
- 统一错误响应：`{"error":{"code":"E_VAULT_LOCKED","message":"..."}}`；部分错误附带结构化详情 `details`（如损坏库解锁失败时 `{"backupAvailable":true}`）。
- 所有 API 响应带 `Cache-Control: no-store`。

### 5.3 `internal/session`

```go
type UserVault struct {
    mu           sync.Mutex
    db           *vault.DB
    lastActivity time.Time
    unlockedAt   time.Time
}
```

- `map[string]*UserVault`，键为 `Ugreen-User-ID`；注册表本身用 `sync.RWMutex` 保护。
- 所有库操作在该用户互斥锁内执行；读操作同样加锁，因为 gokeepasslib 不是并发安全的。
- `lastActivity` 只在持有该用户锁时读写；只有用户操作（解锁、CRUD、导出等 `WithVault`）刷新，`/context` 轮询不刷新。
- 后台 goroutine 每 2 秒检查一次空闲超时；超时调用 `Lock(userID)`。
- 空闲超时默认 120 秒，范围 30~86400 秒，可在设置页修改并持久化到 `settings.json`；`session.Manager.Idle()` 返回当前生效值，`/context` 按它返回。
- `Lock`：调用 `db.Lock()`（对受保护字段 `LockProtectedEntries` 后丢弃 `*vault.DB` 引用），不承诺覆写 Go 字符串中的明文（见 9.5）。
- 同一用户多会话共享同一 `UserVault`，因此锁定对所有会话同时生效。

### 5.4 `internal/vault`

以 `*DB` 为核心对象（内部持有 `*gokeepasslib.Database`、路径与文件基线 `Baseline{Size, SHA256}`），提供包级函数与 DB 方法：

- 包级：`Create(path, password, opts)`、`Open(path, password)`、`RestoreBackup(path, password)`、`Import(path, r, replace)`、`Export(path, w)`、`InspectKDBX(data)`。
- DB 方法：`Save()`、`Lock()`、`Groups`、`CreateGroup`、`UpdateGroup`、`DeleteGroup`、`ListEntries`、`GetEntry`、`CreateEntry`、`UpdateEntry`、`DeleteEntry`、`ExportCSV`、`ImportCSV`。
- 不在本层做 HTTP 错误处理；返回可判定的领域错误（`ErrWrongPassword`、`ErrCorrupt`、`ErrInvalidFormat`、`ErrUnsupportedKDF`、`ErrUnsupportedContent`、`ErrConflict`、`ErrBackupNotFound`、`ErrBackupUnusable` 等）。

KDBX 实现要点：

- 创建：默认 `WithDatabaseKDBXVersion40()`（可选 4.1）；设置 Argon2d 参数与 AES-256（可选 ChaCha20）；自动创建根分组 `root`。
- 打开与损坏判定：`InspectKDBX` 校验签名/版本/Argon2id 拒识 → `validateKDBX4Structure` 不依赖密码校验头部字段帧、头部 SHA-256 与内容块帧边界（畸形/截断判 `ErrCorrupt`，同时避免 gokeepasslib 对畸形帧切片越界 panic）→ 解码时仅“头部 HMAC 不匹配”归为 `ErrWrongPassword`（KDBX4 头部 HMAC 由主密码派生密钥计算），其余解码失败（块 HMAC、解压、XML、解开受保护字段）归为 `ErrCorrupt`。
- 保存：`LockProtectedEntries()` → 备份旧库 → 原子写入新库（`Encode` 后恢复 `UnlockProtectedEntries`），基线与文件 SHA-256 不符时返回 `ErrConflict`。
- 备份恢复：`RestoreBackup` 先以主密码完整验证 `vault.kdbx.bak` 可解锁；验证失败不改磁盘；通过后损坏文件改名保留为 `vault.kdbx.corrupt`，再原子写入备份内容为 `vault.kdbx`，并返回已解锁的新 DB（路径与基线已绑定到恢复后的文件）。
- 保存前执行兼容性检查，见 10.3。
- 原子写：临时文件 → fsync → rename → 目录 fsync（目录 fsync 仅在 Linux 实现，其他平台为 no-op），见 `atomic*.go`。

### 5.5 `internal/users`

- `PathFor(dataDir, uid) = dataDir/users/<sha256(uid) hex>/vault.kdbx`。
- 用户 ID 只来自网关头；客户端不能传入路径片段。
- 目录权限 `0700`，文件权限 `0600`；不存在时按需创建。
- 任何 `..`、分隔符、绝对路径都不参与拼接。

### 5.6 `internal/secure`

- `Zero(b []byte)`：覆写后置空。
- `Generator`：`crypto/rand`，长度 8~128，至少一个选中字符类，支持排除易混淆字符。
- 日志脱敏助手：只允许白名单字段，禁止直接打印 DTO 或请求体。

## 6. 数据模型

### 6.1 用户与存储

| 项 | 值 |
|---|---|
| 路径 | `UGAPP_DATA_DIR/users/<sha256(Ugreen-User-ID)>/vault.kdbx` |
| 备份 | 同目录 `vault.kdbx.bak` |
| 临时文件 | 同目录 `.vault.kdbx.tmp-<random>` |
| 权限 | 目录 0700，文件 0600 |
| 多库 | V0.01 每个用户仅一个库 |

### 6.2 API DTO

```go
type Group struct {
    UUID       string `json:"uuid"`
    Name       string `json:"name"`
    ParentUUID string `json:"parentUuid,omitempty"`
    Notes      string `json:"notes,omitempty"`
    IconID     int    `json:"iconId"`
    CreatedAt  string `json:"createdAt"`
    ModifiedAt string `json:"modifiedAt"`
}

type EntrySummary struct {
    UUID         string `json:"uuid"`
    Title        string `json:"title"`
    Username     string `json:"username"`
    URL          string `json:"url"`
    GroupUUID    string `json:"groupUuid"`
    CreatedAt    string `json:"createdAt"`
    ModifiedAt   string `json:"modifiedAt"`
    LastAccessed string `json:"lastAccessedAt,omitempty"`
}

type EntryDetail struct {
    EntrySummary
    Password string `json:"password"`
    Notes    string `json:"notes"`
}
```

- 列表接口只返回 `EntrySummary`，绝不包含密码或备注。
- 时间统一 RFC3339，UTC。
- UUID 以 32 位十六进制字符串表示。

## 7. API 契约

下表路径均相对于 `/api/v1`（实际为 `/api/v1/...`）。除 `/health` 外均要求网关注入身份。

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/health` | 存活检查，返回 `{"status":"ok"}` |
| GET | `/context` | 返回用户、库状态、CSRF 令牌、空闲超时；同时下发 CSRF Cookie |
| POST | `/vault/create` | 创建当前用户的库 |
| POST | `/vault/unlock` | 解锁当前用户的库 |
| POST | `/vault/lock` | 锁定当前用户的库 |
| POST | `/vault/export` | 下载当前用户的加密库备份 |
| POST | `/vault/import` | 导入用户已有的 `.kdbx`（首次或显式替换） |
| POST | `/vault/restore-backup` | 经用户确认后以 `vault.kdbx.bak` 恢复损坏的库（请求体 `{"masterPassword","confirm":true}`） |
| GET | `/export/csv?includePassword=0|1` | 导出 CSV（默认不含密码明文），公式注入前缀转义 |
| POST | `/import/csv?strategy=skip|overwrite|rename` | 导入 CSV 到指定分组 |
| GET | `/groups` | 分组树 |
| POST | `/groups` | 创建分组 |
| PATCH | `/groups/{uuid}` | 重命名/修改备注 |
| DELETE | `/groups/{uuid}` | 删除分组及其子节点、条目；返回实际删除的分组/条目数量 |
| GET | `/entries?query=&groupUuid=&page=&pageSize=` | 条目摘要列表，不含密码 |
| POST | `/entries` | 创建条目 |
| GET | `/entries/{uuid}` | 条目详情，含密码 |
| PATCH | `/entries/{uuid}` | 修改条目 |
| DELETE | `/entries/{uuid}` | 删除条目 |
| POST | `/password/generate` | 生成密码，不落日志 |
| GET | `/settings` | 读取应用设置（空闲超时秒数） |
| PUT | `/settings` | 修改应用设置（`idleTimeoutSeconds`，30~86400），立即生效并持久化 |

### 7.1 通用约定

- 请求/响应 `Content-Type: application/json; charset=utf-8`。
- 请求体上限 1 MiB；超过返回 413。
- 写操作必须带 `X-CSRF-Token`，且该令牌必须是本服务签发给当前用户的；对应用户的 Cookie（`mixia_csrf_<hash 前缀>`）存在时还须与请求头一致。
- 分页参数：`page` 从 1 开始，`pageSize` 默认 100、最大 500。
- 错误响应：

```json
{"error":{"code":"E_VAULT_LOCKED","message":"密码库已锁定"}}
```

- 部分错误附带 `details` 字段，例如损坏库解锁失败且存在备份时：
  `{"error":{"code":"E_FILE_CORRUPT","message":"数据库文件损坏，可尝试从备份恢复","details":{"backupAvailable":true}}}`。

### 7.2 关键请求

创建：

```json
{
  "masterPassword": "……",
  "kdbxVersion": "4.0",
  "cipher": "aes256",
  "kdfParams": {
    "iterations": 3,
    "memoryMiB": 64,
    "parallelism": 2
  }
}
```

- `kdbxVersion` 可选，默认 `4.0`；允许 `4.1`。
- KDF 固定 Argon2d；`kdfParams` 可选，服务端夹紧：迭代 2–10（默认 3）、内存 64–256 MiB（默认 64）、并行度 1–4（默认 2）。
- `cipher` 可选，默认 `aes256`；允许 `chacha20`。
- 主密码最少 8 个字符；后端不记录、不回显。
- 同时解锁数超过 2 时排队，避免 Argon2 内存叠加导致 OOM。

解锁：

```json
{"masterPassword": "……"}
```

生成密码：

```json
{
  "length": 20,
  "lower": true,
  "upper": true,
  "digits": true,
  "symbols": true,
  "excludeAmbiguous": false,
  "avoidRepeats": false
}
```

### 7.3 错误码

| 错误码 | HTTP | 含义 |
|---|---|---|
| `E_AUTH_REQUIRED` | 401 | 缺少网关身份头 |
| `E_FORBIDDEN` | 403 | 非回环来源或身份不可信 |
| `E_CSRF` | 403 | CSRF 校验失败 |
| `E_INVALID_PASSWORD` | 401 | 主密码错误 |
| `E_VAULT_NOT_FOUND` | 404 | 当前用户尚未建库 |
| `E_VAULT_EXISTS` | 409 | 已存在库，重复创建 |
| `E_VAULT_LOCKED` | 423 | 库未解锁 |
| `E_CONFLICT` | 409 | 库文件在解锁后被外部修改 |
| `E_FILE_CORRUPT` | 422 | KDBX 文件损坏（结构畸形/头部哈希或块 HMAC 失败/解码失败） |
| `E_INVALID_FORMAT` | 422 | 不是有效的 KDBX4 文件（签名或版本不符） |
| `E_UNSUPPORTED_KDF` | 422 | 库使用了 V0.01 不支持的 KDF（如 Argon2id） |
| `E_UNSUPPORTED_CONTENT` | 422 | 库含 V0.01 无法安全保留的内容（附件） |
| `E_BACKUP_NOT_FOUND` | 404 | 不存在可用的 `vault.kdbx.bak` |
| `E_BACKUP_UNUSABLE` | 422 | 备份文件损坏或格式不支持，无法用于恢复 |
| `E_VAULT_UNLOCKED` | 409 | 库处于解锁状态，拒绝执行备份恢复 |
| `E_VALIDATION` | 400 | 参数校验失败 |
| `E_RATE_LIMITED` | 429 | 解锁尝试过多 |
| `E_SAVE_FAILED` | 500 | 保存失败 |
| `E_INTERNAL` | 500 | 未分类内部错误 |

## 8. 关键流程

### 8.1 首次进入

1. 前端加载后调用 `GET /context`。
2. 若 `vault.exists=false`，进入建库/导入页。
3. 用户可新建库（`POST /vault/create`），或上传已有 `.kdbx`（`POST /vault/import`）后解锁。
4. 后端：创建用户目录 → 创建 KDBX 4.0/Argon2d/AES-256 → 原子落盘 → 解密态放入 `session.Manager`。
5. 前端进入库页面。

### 8.2 解锁与锁定

- 解锁：`POST /vault/unlock`；成功后放入会话注册表，更新 `lastActivity`。
- 失败：只有主密码错误计入按用户的失败次数并指数退避，成功清零；文件损坏、KDF 不支持等结构性错误不消耗尝试次数，且按错误类型分别提示。
- 损坏库：解锁返回 `E_FILE_CORRUPT`（或 `E_INVALID_FORMAT`），存在 `.bak` 时附带 `details.backupAvailable=true`；前端展示“从备份恢复…”入口，用户确认并输入主密码后调用 `POST /vault/restore-backup`，后端验证备份可解锁后替换并直接进入解锁态。解锁失败本身不修改任何文件。
- 锁定：`POST /vault/lock`；加密受保护字段并丢弃解密态。
- 空闲：后台每 2 秒检查，超过当前空闲超时（默认 120 秒，设置页可改 30~86400 秒，持久化到 `settings.json`；`IDLE_TIMEOUT_SECONDS` 仅作初值）自动锁定。
- 前端收到 423 时跳转解锁页。

### 8.3 条目 CRUD 与保存

1. 请求进入后取当前用户的 `UserVault`，加互斥锁。
2. 在内存库上执行变更。
3. 保存：备份旧库 → 写临时文件 → `fsync` → `rename` → `fsync` 目录。
4. 成功后更新 `modifiedAt` 与 `lastActivity`；失败则回滚内存变更并返回 `E_SAVE_FAILED`。
5. 保存前计算文件 SHA-256，与最近一次打开/保存后记录的 Baseline 比对；不一致返回 `E_CONFLICT`，保留内存态供用户导出，并要求重新解锁，避免覆盖手工替换的文件。
6. 保存成功后刷新 Baseline。

回滚策略：修改前对目标节点做快照（分组/条目少量字段），失败时恢复；不允许出现“磁盘写失败但内存已改”的状态。

文件锁：假设系统只运行一个后端实例；保存时对同目录的 `vault.lock` 单独加 `flock`，避免 `rename` 替换 inode 导致锁失效，防止意外多实例并发写入。

### 8.4 同一用户多端

- 浏览器与 PC 客户端共享同一 `UserVault`，因此看到同一份数据。
- 任一端的锁定、空闲锁定对其余端立即生效（下一次请求返回 423）。
- 写操作串行化，不存在并发覆盖。
- 前端每 30 秒或在窗口重新可见时刷新 `/context`，同步锁定状态。

### 8.5 备份导出

- `POST /vault/export`：要求解锁且通过 CSRF。
- 直接读取并返回磁盘上的 `vault.kdbx` 原始字节流（不是重新编码），`Content-Disposition: attachment`。
- 导入：`POST /vault/import` 接收原始 KDBX 字节（上限 64 MiB），先校验魔数、版本与 KDF，再原子落盘；已存在库时必须显式 `replace=true`，后端先把旧库原子备份为 `.bak`，UI 提示用户先下载导出。
- 文件名 `vault-<UTC 时间戳>.kdbx`；响应 `no-store`。
- UI 同时提示：卸载应用可能删除 `@appdata`，请先导出。
- 从备份恢复（`POST /vault/restore-backup`）：
  1. 必须携带显式 `confirm: true` 与主密码；库处于解锁状态时拒绝（`E_VAULT_UNLOCKED`）；
  2. 与解锁共用按用户的失败退避，防止通过恢复接口绕过限速猜测主密码；
  3. 先用主密码完整验证 `vault.kdbx.bak` 可解锁；备份不存在返回 `E_BACKUP_NOT_FOUND`，备份损坏/不可用返回 `E_BACKUP_UNUSABLE`，密码错误返回 `E_INVALID_PASSWORD`，以上情况均不改动磁盘；
  4. 验证通过后：当前损坏文件改名保留为 `vault.kdbx.corrupt`（覆盖更早的同类文件），以原子写入把备份内容安装为 `vault.kdbx`，备份文件本身保持不动；随后建立解锁态并返回成功。
  5. 失败回滚：写入新库失败时尽力把 `vault.kdbx.corrupt` 改回 `vault.kdbx`。

### 8.6 保存的原子性

```
1. 若 vault.kdbx 存在：
   a. 复制到 .bak.tmp
   b. fsync(.bak.tmp)
   c. rename(.bak.tmp, vault.kdbx.bak)
   d. fsync(目录)
2. 新内容写入 .vault.kdbx.tmp-<random>
3. fsync(临时文件)
4. rename(临时文件, vault.kdbx)：rename 成功即视为提交完成
5. fsync(目录)；若失败仅记录告警，不回滚内存态
```

rename 之前任一步失败：删除临时文件，保留原文件与旧 bak，返回错误。rename 之后不再回滚，避免磁盘与内存分叉。

## 9. 安全设计

### 9.1 身份信任模型

- 后端只监听 `127.0.0.1`，拒绝非回环来源。
- 只接受 `Ugreen-User-ID` 等网关头上报的身份；`Ugreen-User-ID` 必须恰好出现一次，重复或为空直接拒绝；`Ugreen-Ttk` 的存在性按真机验证结果决定是否强制。
- 真机必须验证网关会剥离或覆盖客户端同名头；若不会，本方案不成立，需改用网关签名或令牌绑定身份。
- 不读取客户端自定义用户字段。
- **不保留开发后门**：不存在 `--dev-insecure-headers`、`DEV_INSECURE_HEADERS` 环境变量或 `X-Debug-User-ID` 等调试身份头；本机联调与 E2E 同样直接使用 `Ugreen-User-ID`（回环来源）。
- **待真机验证**：系统网关是否从回环地址转发；若不成立，需改为网关共享令牌或签名方案。

### 9.2 CSRF 与会话

- `/context` 为当前用户生成 32 字节随机 CSRF 令牌，并在服务端记录 `sha256(token) → (userID, 签发时间)`（有效期 24 小时），写入按用户区分的 Cookie `mixia_csrf_<sha256(uid) 前 8 位十六进制>`（`SameSite=Strict`、`Path=/`，允许 JS 读取），同时在响应体返回。同一浏览器切换用户时各用户 Cookie 互不覆盖。
- Cookie 已存在且**确为本用户签发且在有效期内**时复用，不每次轮换，避免多个标签页互相失效；未签发或属于其他用户的 Cookie 值一律不复用，直接签发新令牌。
- 所有非 GET/HEAD 请求必须带 `X-CSRF-Token`，且令牌必须登记为签发给当前用户（用户 A 的令牌对用户 B 一律 403，无论是否携带 Cookie）；该用户 Cookie 存在时额外做双提交比对（与请求头一致）。WebView/宿主不转发 Cookie 时仅凭请求头，但也必须使用本服务签发给当前用户的令牌。
- 不依赖 Cookie 的 `Secure` 标志做绑定判断；`Secure` 由 `COOKIE_SECURE` 与请求协议（TLS 或 `X-Forwarded-Proto: https`）决定，默认 true。
- 前端收到 `E_CSRF` 时重新拉取 `/context` 并重试一次，处理多标签页令牌过期。
- 身份不依赖自有 Cookie，完全来自网关；因此 CSRF 令牌只用于阻止跨站写入。本设计不使用自有会话 Cookie；若后续引入，必须设置 `HttpOnly`。
- `/context` 轮询不刷新 `lastActivity`，避免空闲锁定永不触发。

### 9.3 解锁限速

- 按 `Ugreen-User-ID` 维护失败计数与 `nextAllowedAt`。
- 连续失败 5 次后开始退避：1s、2s、4s、8s……上限 60s。
- 超过限制返回 429 与 `Retry-After`。
- 解锁与备份恢复（`/vault/restore-backup`）共用同一计数：只有主密码错误计数，成功清零；进程重启后计数重置（可接受）。
- 进程内同时进行的 KDF 派生出不超过 2 个（解锁、创建、恢复均受同一闸门约束），超出排队。

### 9.4 日志

允许字段：事件名、用户 ID 的哈希前缀、条目/分组 UUID、耗时、错误码。
禁止字段：主密码、密码、备注、KDBX 密钥、KDF 输出、请求/响应体、文件内容。
- 当前仅在启动失败、panic（含路径与堆栈）和恢复写回失败等路径使用 `slog` 输出，不记录业务对象或请求体；不包含密码、密钥等敏感值。
- 标准输出由系统写入 `UGAPP_LOG_DIR/{appid}.log`；应用内暂未实现日志轮转。

### 9.5 内存边界（如实说明）

- 主密码在 handler 中转为 `[]byte`，使用后 `secure.Zero`；`gokeepasslib.NewPasswordCredentials(string(password))` 会把主密码复制为不可变字符串，该副本无法覆写，只能等 GC 回收。
- 不把主密码存入 `session.UserVault`。
- 条目、备注明文保存在 gokeepasslib 的 Go 字符串结构中；`DB.Lock()` 仅执行 `LockProtectedEntries()` 后把 `db.inner` 置 nil，**不会也不可能覆写这些字符串**。
- Go 的 GC、字符串不可变、HTTP/JSON 缓冲、socket、swap、core dump 均可能留下副本；文档与 UI 明确“尽力而为，不承诺绝对无残留”，不承诺抵御宿主 root 或进程内存 dump。
- gokeepasslib 在 `Credentials.Passphrase` 中保留 `sha256(主密码)`，保存时需要它。该值是预哈希而非明文，但进程 dump 后可低成本校验候选密码；锁定/关闭时丢弃 DB 引用，不承诺完全清零。

### 9.6 输入与路径

- 所有 `uuid` 必须是 32 位十六进制。
- 标题、用户名、网址、备注限制长度（例如标题/用户名/网址各 1024，备注 64 KiB）。
- 用户 ID 只参与 SHA-256，不直接拼接路径。
- KDBX 解析错误统一映射，不向客户端返回堆栈。

### 9.7 响应头与页面头

API 响应由后端设置：

```text
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'self'
X-Content-Type-Options: nosniff
Referrer-Policy: no-referrer
Cache-Control: no-store
```

- `inner` 模式下 `www` 由系统 Web 服务器托管，后端响应头不会作用于页面本身；页面级 CSP 通过 `index.html` 的 `<meta http-equiv="Content-Security-Policy">` 下发。
- `X-Frame-Options` / `frame-ancestors` 无法通过 meta 设置；必须先真机确认 `inner` 是否为 iframe 承载，再决定是否由系统 Web 服务器或 upk 侧配置。
- CSP 中的 `style-src 'unsafe-inline'` 在真机验证后尽量移除。

## 10. KDBX 兼容性设计

### 10.1 默认与可选

| 维度 | 默认 | 可选 |
|---|---|---|
| KDBX 版本 | 4.0 | 4.1 |
| KDF | Argon2d | 无（V0.01 不支持 Argon2id） |
| 内容加密 | AES-256 | ChaCha20 |

- 默认组合面向 KeePass ≥2.35 的最大兼容性。
- 打开已有库时保持其原有版本与算法，不主动升级。
- 打开 Argon2id 库时，在 KDF 派生前识别 UUID 并返回 `E_UNSUPPORTED_KDF`，不得落入 AES-KDF 分支误报“主密码错误”。
- V0.02 再评估 Argon2id 支持（扩展 gokeepasslib 或替换实现）。
- KDBX3：V0.01 明确提示不支持；V0.02 提供只读。

### 10.2 金样本矩阵

用 KeePass 2.x / KeePassXC 生成并提交测试样本：

- KDBX 4.0 / 4.1
- Argon2d（V0.01 必测）；Argon2id 样本仅用于验证“明确拒绝”，V0.02 再纳入读写矩阵
- AES-256 / ChaCha20
- 含自定义字符串字段、Unicode、历史记录、空分组、大条目

每个样本执行：打开 → 修改一个字段 → 保存 → 重新打开 → 用 KeePassXC CLI 校验。
CI 中可用 `keepassxc-cli` 做开库与读条目校验。

### 10.3 未建模字段保护

gokeepasslib 会从内部模型重建 XML，存在丢失未建模字段的风险。保存前执行：

1. 历史记录由 gokeepasslib 的 `Entry.Histories` 建模，必须原样保留并纳入 round-trip，不得因存在历史而拒绝保存。
2. 扫描附件、未知自定义数据等 V0.01 未完整支持的内容；若不能保证原样保留，返回 `E_UNSUPPORTED_CONTENT`，并提示用户先导出备份。
3. 保存后做 round-trip：重新解析内存输出，比对分组/条目数量、历史条数与关键字段。
4. 金样本测试中比对保存前后的 XML 结构；任何未预期差异视为失败。

## 11. 前端设计

### 11.1 路由与页面

| 路由 | 页面 |
|---|---|
| `/setup` | 首次建库（主密码、确认、KDF 选项折叠） |
| `/unlock` | 解锁 |
| `/vault` | 分组树 + 条目列表 + 搜索 |
| `/vault/entry/:uuid` | 条目详情/编辑 |
| `/settings` | 空闲锁定超时（可修改，30~86400 秒）、剪贴板超时、CSV 导入导出、备份导出 |

使用 hash 路由，`base: './'`，避免网关路径与刷新问题（真机确认）。

- 空闲超时保存在 `settings.json`（默认 120 秒），设置页通过 `PUT /settings` 修改后立即生效；环境变量 `IDLE_TIMEOUT_SECONDS` 仅作为初值。
- 解锁页在库损坏且存在可用备份时展示“从备份恢复…”入口，需用户在弹出的确认对话框中同意后才会调用恢复接口。

### 11.2 状态与请求

- 应用启动时调用 `UGOSCore.init()`，通过 `cloudWindow.useCapacity('getThirdToken')` 取得 `third_token`，后续请求带 `Ugreen-Ttk`。
- Pinia：`context`（用户、库状态、CSRF）、`vault`（分组、条目、查询条件）。
- 请求封装：自动带 `X-CSRF-Token`、`Ugreen-Ttk`、`credentials: 'same-origin'`；收到 423 清空内存状态并跳转 `/unlock`。
- 不把密码、备注、条目内容写入任何持久化存储。

### 11.3 剪贴板

- 使用 `navigator.clipboard.writeText`，必须由用户手势触发。
- 超时默认 10 秒，可配置 3~60 秒，配置值保存在 `localStorage`（非敏感）；到期后尝试 `readText`，仅当内容仍等于所复制值才清空。
- 若浏览器拒绝读取剪贴板，无法安全判断，则不覆盖剪贴板，并在 UI 提示用户手动清除。
- 锁定/离开页面时尽力清空；关闭页面后无法保证，UI 明确说明。

### 11.4 密码展示与生成

- 列表不显示密码；详情页默认掩码，点击“显示”才渲染明文。
- 明文展示 30 秒后自动重新掩码（可配置）。
- 生成器结果可一键填入或复制；不写日志、不进 URL。

### 11.5 国际化（i18n）

- 支持语言：`zh-CN`（简体中文）与 `en-US`（English）；不引入 i18n 依赖，使用轻量自研模块 `web/src/i18n.ts`。
- 文案字典：扁平的 `MessageKey → string` 映射，中文为键集合定义（`as const` 推导 key 类型），英文使用 `Record<MessageKey, string>` 在编译期保证 key 完整；`t(key, params)` 支持 `{name}` 占位符插值。
- 语言判定：用户显式选择（`localStorage["locale"]` 为 `zh-CN` / `en-US`）优先；未显式选择时（默认「跟随系统」，不写入 localStorage）以 UGOS 宿主回传的 NAS 系统语言为准——CloudWindow `ready` 动作返回的 `coreInfo.locale`，并监听 `ugos:locale-sync-parent` 事件；宿主语言不可用（纯浏览器/本地开发/E2E）时回退 `navigator.language`；`zh*` 用简体中文，其余语言一律回退英文。注意：PC 客户端中 `navigator.language` 是访问端电脑的语言，与 NAS 系统语言无关，因此不能作为宿主场景的主判据。
- 运行期切换：设置页「语言 / Language」下拉提供「跟随系统 / 简体中文 / English」，调用 `setLocale()`，`locale` 为 Vue `ref`，界面文案即时重渲染，无需刷新；同时更新 `<html lang>` 与 `document.title`。选「跟随系统」会清除 localStorage 偏好。
- 首屏时序：`main.ts` 在宿主内先尝试获取宿主语言（最多等待约 800ms）再挂载，避免先用访问端语言渲染再切换的闪烁；宿主语言晚到时仍可即时切换。
- 后端错误信息本地化：前端 `api/client.ts` 在所有请求（含 `apiRaw`、CSRF 刷新、退出锁定）附带 `Accept-Language: zh-CN|en-US`；后端最外层 `languageMiddleware` 解析 `Accept-Language`（zh* → zh-CN，en* → en-US，缺失/其他 → zh-CN 兼容旧行为）并包装 ResponseWriter，`writeError` / `writeErrorDetails` 按语言查 `errorMessagesEN`（中文文案为规范键，未命中回退中文）。
- 数据字段（条目标题、备注等）保持 UTF-8 原样；时间显示使用当前 locale 的 `toLocaleString(locale)`。

## 12. 测试策略

### 12.1 单元测试

- `users`：路径映射、非法用户 ID、目录权限。
- `secure`：清零、生成器字符集与每类至少一个、长度边界。
- `vault`：创建参数、错误密码、损坏文件、原子保存失败注入。
- `session`：同用户共享、注册表并发、空闲锁定、限速；使用 `-race` 运行。

### 12.2 集成测试

- 临时数据目录下走完整 HTTP 流程：context → create → unlock → CRUD → lock → unlock。
- 多用户隔离：两个 uid 的库互不可见。
- 并发保存：同一用户并发 PATCH，最终状态一致且无损坏。
- 原子性：在 rename 前注入失败，原文件与 bak 均可用。
- 错误映射：错误密码、缺失库、损坏文件、超大请求体、Argon2id 库返回 `E_UNSUPPORTED_KDF`。
- 导入：首次导入、替换需显式确认、非法魔数/版本/KDF 被拒绝、导入后原子落盘。
- 身份：重复 `Ugreen-User-ID` 头被拒绝。

### 12.3 兼容性与 E2E

- 金样本矩阵见 10.2。
- Playwright：建库 → 新建分组/条目 → 搜索 → 复制 → 锁定 → 解锁。
- 模拟网关头；PC 客户端真机做一次冒烟。

### 12.4 安全测试

- 日志断言：全流程日志不含密码、备注、KDF 输出。
- CSRF：无令牌写请求必须 403。
- 路径穿越：伪造 uid、uuid 不能逃逸用户目录。
- 限速：连续错误密码触发 429。
- 响应头：CSP、no-store、nosniff 等存在。
- 覆盖率 ≥80%。

## 13. 构建与打包

### 13.1 构建

```bash
# 后端
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o rootfs_amd64/bin/mixiavault ./cmd/mixiavault
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o rootfs_arm64/bin/mixiavault ./cmd/mixiavault

# 前端
cd web && npm ci && npm run build
rm -rf ../rootfs_common/www/* && cp -r dist/* ../rootfs_common/www/
```

- 前端资源使用带哈希的文件名，避免系统 Web 服务器缓存旧版本。
- 构建时 `base: './'`，所有资源使用相对路径；API 仍走绝对 `/api/v1`。

### 13.2 打包

```bash
ugcli check
ugcli pack --arch all --build 1
```

- 产物：`build_dir/pkgs/upk/{arch}_nasync_com.yw1573.mixiavault_0.1.0.0001.upk`
- 必须在 Linux 上打包，保留 `0755` 执行位。
- 图标：256×256 PNG，<100 KB。
- 版本号建议从 `0.01.0` 调整为 `0.1.0`（`x.y.z` 语义更规范，待确认）。
- `project.yaml` 同步修正：`allow_add_access_path` 改为 `false`（V0.01 不使用用户目录）；原生二进制目录由 `images/` 改为 `bin/`；健康检查路径为 `/api/v1/health`；`supports: [pc, app]`（桌面端与移动端）、`open_type: inner`、`only_admin: false`（多用户）。

### 13.3 CI

- GitHub Actions，Ubuntu。
- 步骤：Go 测试 → 前端单测 → 构建双架构 → 前端构建 → `ugcli check` → 打包 → 上传产物。
- `golangci-lint`、`npm run lint`、`npm run typecheck` 作为质量门。

## 14. 里程碑

| 阶段 | 交付 | 验证 |
|---|---|---|
| M0 | 本设计文档、需求修订 | 评审通过 |
| M1 | Go 服务骨架、身份中间件、健康检查、SIGTERM | `curl` 带模拟头返回 200；`kill -TERM` 10 秒内退出 |
| M2 | Vault 核心：建库/开库/导入/保存/锁定/备份 | 金样本双向读写通过；导入与 Argon2id 拒绝路径通过 |
| M3 | 分组/条目/搜索/生成器 API + Vue 页面 | Playwright 全流程通过 |
| M4 | 安全加固：CSRF、限速、CSP、日志脱敏 | 安全测试通过 |
| M5 | 双架构打包、256 图标、真机安装 | NAS 冒烟清单全过 |
| M6 | CI 流水线 | 流水线绿、产物可下载 |

## 15. 风险与待验证

| 风险/未知 | 影响 | 处理 |
|---|---|---|
| 网关是否从回环转发 | 决定 9.1 是否成立 | M1 真机验证；不成立则改用网关令牌方案 |
| `www` 实际访问路径与 base | 前端 404 | M1 真机确认；hash 路由兜底 |
| gokeepasslib 保存保真度 | 丢字段/附件 | 金样本 + round-trip；必要时升级库或 fork |
| 卸载删除 `@appdata` | 用户数据丢失 | 导出备份 + UI 强提示 |
| Go 内存清零边界 | 明文残留 | 尽力覆写 + 文档声明 |
| 网关不剥离客户端同名身份头 | 身份伪造、越权读库 | M1 真机注入重复头验证；失败则改用网关签名或令牌绑定 |
| gokeepasslib 不支持 Argon2id | 部分 KeePass 库无法打开 | V0.01 返回 `E_UNSUPPORTED_KDF`；V0.02 扩展实现 |
| UGOS 使用 HTTP | `Secure` Cookie 被丢弃，写请求全部 403 | `COOKIE_SECURE` 可配置；真机确认协议 |
| PC 客户端 WebView 差异 | 剪贴板/路由异常 | Playwright + 真机冒烟 |
| 应用被宿主以 iframe 嵌入 | `frame-ancestors 'none'` / `X-Frame-Options: DENY` 会阻断 | 真机确认打开方式；若为 iframe，改为允许宿主来源 |
| 应用中心审核要求 | 上架失败 | 提前核对隐私政策、图标、权限、许可链接 |

## 16. 决策记录

| 编号 | 决策 | 理由 |
|---|---|---|
| ADR-001 | 产品形态为绿联 NAS 原生应用，Web + PC 客户端共用同一前端 | 官方打包规范与 `open_type: inner` 能力 |
| ADR-002 | 后端使用 Go | 官方支持编译型后端；单一静态二进制 |
| ADR-003 | 服务端解密，前端只收发 JSON | 实现量最小，与单一解锁态契合 |
| ADR-004 | 默认 KDBX 4.0 + Argon2d + AES-256；V0.01 不支持 Argon2id | 兼容性优先；gokeepasslib v3.7.0 仅实现 Argon2d |
| ADR-005 | 每用户单一解锁态，所有会话共享 | 避免多端覆盖，语义简单 |
| ADR-006 | 库文件放 `UGAPP_DATA_DIR/users/<hash(uid)>` | 隔离清晰，不依赖用户手动授权目录 |
| ADR-007 | 不引入独立桌面程序 | PC 客户端只是宿主，复用同一 Web 应用 |
| ADR-008 | 提供 `/vault/import` 上传已有 `.kdbx` | 满足“打开已有库”，且应用数据目录不对用户可见 |
| ADR-009 | 损坏判定不依赖密码（头部 SHA-256 / 结构帧），仅头部 HMAC 失败归为密码错误 | 避免损坏库被误报为“主密码不正确”，使备份恢复入口可被正确触发 |
| ADR-010 | 备份恢复必须经用户明确同意（`confirm:true` + 前端确认对话框）且先用密码验证备份 | 不自动改动用户数据；验证失败不改磁盘 |
| ADR-011 | CSRF 令牌与签发用户绑定，Cookie 名按用户区分 | 杜绝用户 A 的令牌被用于用户 B 的请求；同浏览器多用户互不覆盖 |
| ADR-012 | 移除开发身份后门（`DEV_INSECURE_HEADERS` / `X-Debug-User-ID`） | 发布产物不含任何绕过网关身份校验的开关 |
