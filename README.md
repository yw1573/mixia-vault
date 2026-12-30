# 密匣 | mixia-vault

绿联 NAS 原生应用（UGOS Pro），通过浏览器桌面、绿联云 PC 客户端或手机客户端打开，Go 后端 + Vue 前端，兼容 KeePass KDBX4，重视内存安全。

Native app for UGNAS (UGOS Pro), opened from the browser desktop, UNGREEN Cloud PC client, or mobile client; Go backend + Vue frontend, KeePass KDBX4 compatible, with strong memory safety.

白天做牛马，晚上做开源。

Toil like a beast of burden by day; contribute to open source by night.

## 功能

- 多用户隔离：每个 NAS 用户拥有独立密码库（`users/<sha256(uid)>/vault.kdbx`），管理员无法读取他人库。
- KDBX4 读写：默认 KDBX 4.0 + Argon2d + AES-256，可选 KDBX 4.1 与 ChaCha20；可导入已有 `.kdbx`（校验魔数/版本/KDF，替换前保留 `.bak`）。
- 分组与条目管理：分组树、条目 CRUD、跨分组迁移、搜索（标题/用户名/网址，不检索密码）、分页。
- 密码生成器：`crypto/rand`，长度 8~128，每类选中字符至少 1 个，可选排除易混淆字符、避免相邻重复。
- 安全操作：密码默认掩码；剪贴板复制后定时清空（仅当内容未变）；空闲自动锁定（默认 120 秒，可在设置页调整）；关闭页面时尽力锁定。
- 界面语言：简体中文 / English，默认跟随系统（优先 NAS 系统语言，非 NAS 环境回退浏览器语言，非中文回退英语），可在设置页切换并记住选择。
- 备份与恢复：每次保存前自动把上一版原子备份为 `vault.kdbx.bak`；解锁时发现库文件损坏会明确提示，**仅在用户确认并验证主密码可解开备份后**才用备份恢复，损坏文件另存为 `vault.kdbx.corrupt`。
- CSV 导入导出：默认不导出明文密码，导出时转义公式注入前缀，导入支持跳过/覆盖/重命名策略。

## 安全设计要点

- 身份只来自系统网关注入的 `Ugreen-User-ID`（必须恰好出现一次，且来源必须是回环地址）；**没有任何调试用身份头或环境变量后门**。
- 服务只监听 `127.0.0.1:31573`。
- CSRF 令牌与签发用户绑定：用户 A 的令牌对用户 B 无效；无 Cookie 的 WebView 场景同样要求令牌由本服务签发给当前用户。Cookie 名按用户区分（`mixia_csrf_<hash 前缀>`）。
- 解锁与备份恢复共用按用户的失败退避（第 5 次起指数退避，上限 60 秒）；KDF 并发上限为 2，防止 Argon2 内存叠加 OOM。
- 响应头：CSP、`Cache-Control: no-store`、`X-Content-Type-Options: nosniff`、`Referrer-Policy: no-referrer`。
- 日志禁止记录主密码、条目密码、备注、KDF 输出与请求/响应体。

### 内存安全边界（如实说明）

- 主密码在 handler 中转为 `[]byte` 并在使用后覆写；但 `gokeepasslib` 内部会把密码复制为不可变字符串/哈希，锁定与关闭时只重新加密受保护字段并释放引用，**Go 的 GC 与不可变字符串意味着无法保证明文绝对不残留在内存中**。
- 锁定 / 进程退出时尽力减少驻留；不承诺抵御宿主 root 或进程内存 dump。

## 架构

```
浏览器 / 绿联云 PC 客户端
        │  网关注入 Ugreen-User-* 身份头
        ▼
Go 后端 127.0.0.1:31573（/api/v1/*）
  ├─ internal/httpapi   路由、身份、CSRF、限速、响应头、错误映射
  ├─ internal/session   每用户解锁态、空闲锁定、串行化
  ├─ internal/vault     KDBX 读写、损坏判定与备份恢复、CSV、原子保存
  ├─ internal/users     uid 哈希与目录隔离
  ├─ internal/secure    密码生成、敏感字节覆写
  └─ internal/settings  应用设置（空闲超时）持久化
        │
        ▼
UGAPP_DATA_DIR/
  ├─ settings.json
  └─ users/<sha256(uid)>/
       ├─ vault.kdbx
       ├─ vault.kdbx.bak
       └─ vault.kdbx.corrupt   （仅在执行过备份恢复后出现）
```

- `launcher/`：UGOS 沙箱里先用 Go 1.23 构建的启动器清除宿主注入的 `GODEBUG`，再 exec 真正的后端 `mixiavault-bin`。
- `web/`：Vue 3 + Vite + TypeScript + Pinia 前端；`mixiavault/` 为应用打包目录（rootfs、project.yaml 与构建产物）。

## 开发与测试

依赖：Go 1.25+、Node 22+。

```bash
# 后端
go vet ./...
go test ./... -race -cover

# 前端
cd web
npm ci
npm run test
npm run build

# 交叉编译双架构后端
make backend

# 打包（需要绿联 ugcli，在 Linux 上执行）
make package
```

本地联调后端可用真实网关身份头（来自回环即被接受），例如：

```bash
UGAPP_DATA_DIR=./data go run ./cmd/mixiavault
curl -H 'Ugreen-User-ID: dev-user' http://127.0.0.1:31573/api/v1/context
```

设计文档见 `docs/superpowers/specs/2026-10-21-mixia-vault-design.md`，需求文档见 `docs/SRC.md`。

## 免责声明与许可

- [免责声明 | Disclaimer](DISCLAIMER.md)
- [MIT License](LICENSE)
