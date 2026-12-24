# TokenGo

自托管的 OpenAI 兼容网关。一个 Go 服务同时提供用户端 `/`、管理端 `/admin/` 和 API `/v1`。用户各自持有上游账号并承担其调用费用。服务器需要能合法访问对应服务，部署网关不能保证供应商在特定地区提供服务。

## 本地启动

需要 Go 1.27+、Git、Node.js 22.12+ 和 npm。使用 Gin、go-common v0.4.0、GORM、Fx、SQLite、Vue 3、Vite 和 Element Plus。在仓库根目录执行以下 Bash 命令。

```bash
./scripts/build.sh
go test -tags nomsgpack ./...
go vet -tags nomsgpack ./...
read -rp '管理员邮箱: ' ADMIN_EMAIL
read -rsp '初始密码（12–72 字节）: ' ADMIN_PASSWORD
export ADMIN_EMAIL ADMIN_PASSWORD
./tokengo
```

管理员仅在邮箱尚未注册时创建，已有用户不会自动提升权限。初始化成功后可在下次启动前执行 `unset ADMIN_EMAIL ADMIN_PASSWORD`。如果不设置这两个变量，仍可使用普通用户功能。没有默认管理员密码。请在开放注册前完成管理员初始化。

默认监听 127.0.0.1:8080，可用 LISTEN_ADDR 修改。存活与就绪检查为 GET /health/live 和 GET /health/ready，兼容 /healthz。可用 `node scripts/build-frontend.mjs web` 或 `node scripts/build-frontend.mjs web-admin` 独立构建。静态文件内嵌，更新前端后需重新编译并重启 Go 服务。后端开发可执行 `go run -tags nomsgpack ./cmd/server`。

## 接入

1. 在用户端注册，选择 OpenAI、DeepSeek 或 Qwen，输入该服务商签发的 API Key 和实际模型名，再设置别名，例如 my-chat。更换服务商时须重新输入密钥。
2. 在“代理密钥”中创建密钥并立即保存。每个密钥可使用该账号全部模型。客户端只需要代理密钥、别名以及控制台显示的 Base URL。
3. 将代理密钥安全注入环境变量 TOKENGO_KEY。替换下面的示例域名，再执行请求。

```bash
BASE_URL=https://ai.example.com/v1
curl -fsS "$BASE_URL/models" -H "Authorization: Bearer $TOKENGO_KEY"
curl -N "$BASE_URL/chat/completions" \
  -H "Authorization: Bearer $TOKENGO_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"my-chat","messages":[{"role":"user","content":"你好"}],"stream":true}'
```

支持 GET /v1/models 和 POST /v1/chat/completions、/v1/responses、/v1/embeddings。POST 接受最大 16 MiB 的 JSON，上游总超时 10 分钟。按账号与别名替换 model，成功响应保留上游原始内容（包括真实模型名），支持 SSE。上游错误正文会被隐藏。不同服务商、模型支持的接口和参数有差异。暂未实现文件、音频、图像、多轮 Responses 对象管理等接口。

## 部署

同一工作目录保留 tokengo、configs/ 和可写的 data/。使用独立低权限账号运行，单实例部署。服务器放行所需 HTTPS 目的地 api.openai.com、api.deepseek.com、dashscope.aliyuncs.com。域名解析到服务器后，可用以下 Caddyfile 在同机终止 TLS，替换为实际域名。

```caddyfile
ai.example.com {
    reverse_proxy 127.0.0.1:8080 {
        flush_interval -1
    }
}
```

公网部署前配置访问频率与并发限制，限制后台来源，避免记录 Authorization、密钥或请求正文。当前注册无邮箱验证，无计费、用户配额或找回密码功能。注册与登录共用基础限流。会话保存于浏览器标签页，24 小时过期。停用账号会清除会话并暂停其代理密钥，重新启用后原密钥可用。撤销密钥不会中断已开始的请求。

用户密码使用 bcrypt，代理密钥只存 SHA-256 摘要，上游凭证使用 AES-GCM 加密。首次运行生成 data/master.key，请限制访问权限。停机后备份完整 data/，分别保护数据库与密钥，恢复时必须配套。生产建议将主密钥移入独立的密钥管理系统。迁移记录在 schema_versions 表，升级前请做完整备份。

## 配置与运维

- 先读 configs/application.yaml，按需叠加 application-dev.yaml 或 application-pro.yaml。定位参数 --base-dir、--config-dir、--data-dir、--profile 优先于 APP_BASE_DIR、APP_CONFIG_DIR、APP_DATA_DIR、APP_PROFILE。相对目录按 base-dir 解析。APP_SERVER_PORT 和 APP_SERVER_HOST 可覆盖 LISTEN_ADDR。可信代理环境变量 APP_SERVER_TRUSTED_PROXIES 使用 JSON 数组。
- SQLite 默认文件 data/app.db。独立配置由 GITGO_DB_CONFIG 选择 configs/ 内带 database 根键的 YAML，整段替换。切库须单独迁移，GITGO_DB_DRIVER 改写独立文件驱动时必须同时提供 GITGO_DB_DSN。网络数据库凭证只通过受控环境注入。已验证 SQLite、PostgreSQL 16 和 MySQL 8.4 的核心流程。启动 Docker 后可用 `python3 scripts/tests/database.py postgres` 或 `python3 scripts/tests/database.py mysql` 在独立的临时容器中复验。
- 管理员密码重置需先停服，在原配置和数据目录安全注入 ADMIN_EMAIL 及新 ADMIN_PASSWORD 后执行 `./tokengo --reset-admin`，成功后撤掉变量再启动。仅对已有管理员生效，同时撤销其会话和所有代理密钥。
- 构建发布包可运行 `node scripts/build-frontend.mjs all` 再运行 `node scripts/package.mjs 1.1.0 linux/amd64,linux/arm64,windows/amd64`。Windows 下可调用 scripts/build-platforms.cmd。发布前核对代码版本，以干净工作区构建。release/ 中的压缩包按平台分开，解压后在 Linux 上执行 `sha256sum -c SHA256SUMS`，通过可信渠道单独验证压缩包来源。
- Linux 发布目录执行 `sh tokengo.sh` 查看用法。支持 start、stop、restart、status、logs。独立运行需 flock 和 /proc，日志写入 logs/tokengo.log，建议 logrotate 每日轮转、保留 14 天。systemd 主机可由 root 在独立解压目录运行 `sh install-linux.sh`，默认安装到 /opt/tokengo，数据在 /var/lib/tokengo，环境变量文件 /etc/tokengo.env 应限制为 root 可读。非默认端口请传 READY_URL。升级前关闭独立进程并备份，不允许多个实例同时迁移。
- 恢复目标建议 RPO 24 小时、RTO 1 小时，须按实际数据量验证。每日停写关库，打包 configs/ 和 data/，校验摘要后分离保护密钥和数据库，异地加密保留 30 天。升级失败时停止服务，恢复匹配的程序、Unit（安装器保存 .previous）、配置、数据库和主密钥，执行 systemctl daemon-reload，再启动并验证就绪、登录、模型和密钥。不可直接用旧程序连接已变更的数据库。

工程范围、验收证据与未完成项见 [文档索引](docs/README.md)。
