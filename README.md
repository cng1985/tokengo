# TokenGo

自托管的 OpenAI 兼容网关。一个 Go 服务同时提供用户端 `/`、管理端 `/admin/` 和 API `/v1`。用户各自持有上游账号并承担其调用费用。服务器需要能合法访问对应服务，部署网关不能保证供应商在特定地区提供服务。

## 本地启动

需要 Go 1.25+、GCC、Node.js 22.12+ 和 npm。使用 Gin、GORM、Fx、SQLite、Vue 3、Vite 和 Element Plus。在仓库根目录执行以下 Bash 命令。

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

默认监听 127.0.0.1:8080，可用 LISTEN_ADDR 修改。健康检查为 GET /healthz。前端更新后可单独执行 `npm --prefix web run build` 或 `npm --prefix web-admin run build`。后端开发可执行 `go run -tags nomsgpack ./cmd/server`。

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

同一工作目录保留 tokengo、web/dist、web-admin/dist 和可写的 data/。使用独立低权限账号运行，单实例部署。服务器放行所需 HTTPS 目的地 api.openai.com、api.deepseek.com、dashscope.aliyuncs.com。域名解析到服务器后，可用以下 Caddyfile 在同机终止 TLS，替换为实际域名。

```caddyfile
ai.example.com {
    reverse_proxy 127.0.0.1:8080 {
        flush_interval -1
    }
}
```

公网部署前配置访问频率与并发限制，限制后台来源，避免记录 Authorization、密钥或请求正文。当前注册无邮箱验证，无计费、用户配额或找回密码功能。注册与登录共用基础限流。会话保存于浏览器标签页，24 小时过期。停用账号会清除会话并暂停其代理密钥，重新启用后原密钥可用。撤销密钥不会中断已开始的请求。

用户密码使用 bcrypt，代理密钥只存 SHA-256 摘要，上游凭证使用 AES-GCM 加密。首次运行生成 data/master.key，请限制访问权限。停机后备份完整 data/，分别保护数据库与密钥，恢复时必须配套。生产建议将主密钥移入独立的密钥管理系统。数据库使用 GORM 自动迁移，升级前请备份。
