# KeePass 金样本（golden samples）

## 来源

本目录样本拷贝自 gokeepasslib v3.7.0 模块缓存中库作者维护的测试样本：

- 源目录：`github.com/tobischo/gokeepasslib/v3@v3.7.0/tests/`
- 主密码：`abcdefg12345678`（上游 `shared_for_test.go` 的 `examplePassword` 常量）

本机无 KeePassXC / KeePass / docker，无法独立生成样本；gokeepasslib 的
tests 目录是可获得的最接近真实 KeePass 的样本集（上游作者用 KeePass 2.x
生成 `kdbx4/example.kdbx`，`kdbx41/example.kdbx` 在其基础上补充 KDBX 4.1
特性——见上游 `kdbx41_test.go:365` 注释）。

## 样本清单

| 文件 | 格式 | 加密 | KDF | 内容 | 用途 |
|---|---|---|---|---|---|
| `golden-kdbx40-aes.kdbx` | KDBX 4.0 | AES-256 | Argon2d | 8 分组、4 条目、4 条历史、1 个自定义字段、2 个附件（"Hello world" 二进制） | 读取兼容性回归 |
| `golden-kdbx40-chacha.kdbx` | KDBX 4.0 | ChaCha20 | Argon2d | 同上 | 读取兼容性回归（ChaCha20） |
| `golden-kdbx41-aes.kdbx` | KDBX 4.1 | AES-256 | Argon2d | 同上（含 KDBX 4.1 元素） | 读取兼容性回归（4.1） |
| `golden-kdbx31.kdbx` | KDBX 3.1 | AES-256 | AES-KDF | KeePass 3.1 格式 | 验证 Open 明确拒绝 KDBX 3 |

三个 4.x 样本内容同源（KeePass example 数据库的变体）：根分组 `example`，
`General` 组含 `Sample Entry`（密码 `Password`）与 `Sample Entry2`
（密码 `AnotherPassword`），`Windows` 组含两个 `File test` 条目，其中
`File test - Copy` 带一个自定义字段 `test`。样本无 Unicode 内容。

## 已知限制

三个 4.x 样本均含 KeePass 附件（Hello world 二进制）。`checkCompatible`
拒绝保存含附件的库（`ErrUnsupportedContent`），因此 `golden_test.go` 只做
Open 成功 + 字段读取断言，不做写回往返。上游 tests 目录中不存在不含附件的
KDBX 4.x 样本（`example-chacha.kdbx`、`example-twofish.kdbx` 实为 KDBX 3.1
变体，无法用作 4.x 往返样本）。

## 待办

真机 / CI 环境有 KeePassXC 时，应替换或增补为独立生成的样本：
KeePass ≥2.48 或 KeePassXC 生成，含 Argon2d、Unicode、自定义字段、
历史记录，并至少一个无附件的 4.0/4.1 样本用于完整写回往返测试。
