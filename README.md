# TokenGo

自托管的 OpenAI 兼容网关。一个 Go 服务同时提供用户端 `/`、管理端 `/admin/` 和 API `/v1`。用户各自持有上游账号并承担其调用费用。服务器需要能合法访问对应服务，部署网关不能保证供应商在特定地区提供服务。

## 本地启动

需要 Go 1.27+、Git、Node.js 22.12+ 和 npm。使用 Gin、go-common v0.4.0、GORM、Fx、SQLite、Vue 3、Vite 和 Element Plus。在仓库根目录执行以下 Bash 命令。

```bash
./scripts/build.sh
go test -tags nomsgpack ./...
go vet -tags nomsgpack ./...
./tokengo
```

### 管理中心

进入 `/admin/` 后，可在侧栏切换用户管理、Token 统计、操作日志和请求调试。桌面端点击左上角菜单可折叠侧栏，手机端点击同一按钮打开导航。底部服务状态来自 `/health/ready`，每分钟更新一次。

用户管理顶部显示全部账号数量（包含管理员），搜索与状态筛选只影响列表和分页。管理员账号不可停用。点击正常账号旁的「调试」可预填用户 ID，开启采集仍需手动确认。操作日志支持在最近 100 条记录内搜索操作人 ID 或操作内容。

### 首次登录管理端

打开 `/admin/`，默认用户名为 `admin`。未配置管理员且数据库中没有管理员时，程序首次启动会生成随机密码，写入 `data/password.txt`。文件中只有一行密码。自定义数据目录时以 `--data-dir` 或 `APP_DATA_DIR` 指定的目录为准，默认 systemd 安装路径为 `/var/lib/tokengo/password.txt`。

- 请将初始密码保存到密码管理器，确认能登录后删除明文文件。请勿上传、分享或把该文件打包进备份。Linux 文件权限为 0600，Windows 请限制数据目录的访问权限。
- 账号存在后重启不会重置密码，删除文件也不会重新生成。修改文件不能更改登录密码。若数据库没有管理员但同名文件已存在，先核实数据库与数据目录是否配套，再将旧文件安全移走并重启。
- 已有邮箱管理员继续用原邮箱登录，不会自动新增 admin。若部署时显式提供 ADMIN_PASSWORD（12–72 字节），使用该初始密码且不生成文件。可同时提供 ADMIN_EMAIL 自定义管理员邮箱。已有同名普通用户不会被提升为管理员。

默认监听 127.0.0.1:8080，可用 LISTEN_ADDR 修改。存活与就绪检查为 GET /health/live 和 GET /health/ready，兼容 /healthz。可用 `node scripts/build-frontend.mjs web` 或 `node scripts/build-frontend.mjs web-admin` 独立构建。静态文件内嵌，更新前端后需重新编译并重启 Go 服务。后端开发可执行 `go run -tags nomsgpack ./cmd/server`。

## 接入

1. 登录用户端，进入「模型配置 → 模型供应商」。选择 OpenAI、DeepSeek、Qwen 或 MiniMax，填写一次 API Key。服务地址由预设类型自动带入。
2. 在「统一模型」添加对外模型编码。显示名称和上游编码默认沿用该编码，只有一个供应商时自动选中。若先创建了统一模型，可在「供应商模型」中补充连接、选择上游编码并测试。上下文窗口仅用于展示，不会主动截断请求。
3. 在“代理密钥”中创建密钥并立即保存。每个密钥可使用该账号全部模型。客户端只需要代理密钥、别名以及控制台显示的 Base URL。
4. 将代理密钥安全注入环境变量 TOKENGO_KEY。替换下面的示例域名，再执行请求。

```bash
BASE_URL=https://ai.example.com/v1
curl -fsS "$BASE_URL/models" -H "Authorization: Bearer $TOKENGO_KEY"
curl -N "$BASE_URL/chat/completions" \
  -H "Authorization: Bearer $TOKENGO_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"my-chat","messages":[{"role":"user","content":"你好"}],"stream":true}'
```

## OpenAI 兼容范围

以 [OpenAI OpenAPI](https://github.com/openai/openai-openapi) 2.3.0 为基准，按方法和路径去重后的 430 项见 [路由清单](internal/platform/ai/routes.txt)。查询参数（包括 beta=true）单独传递。模型列表和详情展示当前账号的别名，其余操作发往已配置的服务商。成功响应保留原始内容和真实模型名，上游错误正文会被隐藏。上游必须支持所用接口、模型及参数。

| 密钥 | 权限与签发方式 |
| --- | --- |
| 推理 | 已有密钥和默认新密钥。模型发现、Chat Completions、Completions、Responses 创建与压缩、输入计数、向量、图像、语音、转录、翻译和内容审核。 |
| 项目 | 在用户端「代理密钥」选择「创建项目密钥」。额外开放已存响应和聊天记录、文件、分片上传、批处理、视频、向量库、微调任务、Assistants、Threads、Conversations、Agents、Realtime 等项目操作。可读取、删除数据和产生费用。 |
| 管理 | 登录会话向 `POST /api/keys` 显式提交 `{"scope":"management"}`。额外开放组织、项目角色、保险库、Webhook 配置、安全管理与微调检查点权限。须使用具备对应权限的上游凭证。 |

所有密钥都可选择当前用户的全部模型。请按最小权限签发，独立账号隔离上游管理凭证，只在受信任的服务端保存。撤销代理密钥不会撤销已向上游创建的其他凭证或任务。

请求体或查询中的 model 填模型别名。没有 model 时，单配置账号自动选择，多配置账号用 `X-TokenGo-Model` 指定别名。该头只选择路由，不自动补写请求字段。用同一配置创建与访问资源，批处理文件、工具参数等内部引用请使用真实上游名称。Python SDK 示例使用项目密钥，替换其中的别名。

```python
import os
from openai import OpenAI

client = OpenAI(
    api_key=os.environ["TOKENGO_KEY"],
    base_url="https://ai.example.com/v1",
    default_headers={"X-TokenGo-Model": "my-chat"},
)
print(client.responses.create(model="my-chat", input="你好").output_text)
print(client.files.list(limit=5))
```

普通请求上限 16 MiB。multipart/form-data 包含边界在内上限 513 MiB，大文件使用临时磁盘，超限请使用 Uploads 分片。HTTP 上游超时 10 分钟。代理支持 SSE、二进制、Range 和 WebSocket（/v1/realtime、/v1/realtime/translations、/v1/responses、/v1/live/sessions 及 fork、attach）。多模型的 WebSocket 在握手时指定别名，一条连接固定一个模型，单条消息最大 16 MiB，默认连接预算 15 分钟。反向代理需允许升级连接、关闭流式缓冲并配置上传大小。WebRTC 支持 HTTP 信令，媒体需要客户端直连上游。Webhook 事件由上游投递到配置的地址。下载和查询不会重复累加历史 token，统计以可解析的 usage 为准。

维护时从官方仓库获取 openapi.yaml，执行 `python3 scripts/openai_routes.py openapi.yaml`，审查路由变更和权限后更新测试。自动测试使用本地上游，不代表第三方服务商具备全部能力。

## 供应商复用和升级（1.5.0）

- 一个供应商可连接多个统一模型。同一供应商类型可配置多个账号，请分别命名。编辑时密钥留空会保留原值，更新密钥影响该供应商全部连接。供应商类型固定，切换服务请另建供应商。
- 统一模型、供应商和连接均启用时，才可在 AI 对话及 /v1/models 中使用。每对模型与供应商只允许一条连接。多个可用连接按优先级从小到大选择，同级取最早创建者。测试连接仅向指定供应商请求。实际调用失败不会自动切换到其他供应商。
- 删除统一模型会移除它的连接，保留共享凭证和历史用量。删除供应商前需先删除对应连接。
- 升级前停服，备份原程序、configs、data（含 master.key）及外部数据库。替换可执行文件后首次启动自动执行第 3 版迁移，按用户、服务商类型和相同密钥合并凭证，原模型别名、实际模型编码和代理密钥保持可用。旧表的密钥迁移后会清空，回退必须同时恢复升级前数据库和对应 master.key，不能只替换回旧程序。
- GET /api/me 的 catalog 返回 unified、suppliers、bindings 和 providers。使用会话向 POST /api/catalog/{unified|suppliers|bindings} 提交完整配置，带 ID 时更新。删除使用 DELETE /api/{unified|suppliers|bindings}/:id。POST /api/models/test 支持可选 BindingID。旧版 POST /api/models 仍可用于单连接配置，多连接请在新页面编辑。

## 部署

同一工作目录保留 tokengo、configs/ 和可写的 data/。使用独立低权限账号运行，单实例部署。服务器放行所需 HTTPS 目的地 api.openai.com、api.deepseek.com、dashscope.aliyuncs.com、api.minimaxi.com。域名解析到服务器后，可用以下 Caddyfile 在同机终止 TLS，替换为实际域名。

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
- 管理员密码重置需先停服，在原配置和数据目录安全注入新 ADMIN_PASSWORD（默认账号 admin 无需指定邮箱，其他管理员另设 ADMIN_EMAIL）后执行 `./tokengo --reset-admin`，成功后撤掉变量再启动。仅对已有管理员生效，同时撤销其会话和所有代理密钥。重置不会改写初始密码文件，请删除已失效的明文文件。
- 构建发布包可运行 `node scripts/build-frontend.mjs all` 再运行 `node scripts/package.mjs 1.1.0 linux/amd64,linux/arm64,windows/amd64`。Windows 下可调用 scripts/build-platforms.cmd。发布前核对代码版本，以干净工作区构建。release/ 中的压缩包按平台分开，解压后在 Linux 上执行 `sha256sum -c SHA256SUMS`，通过可信渠道单独验证压缩包来源。
- Linux 发布目录执行 `sh tokengo.sh` 查看用法。支持 start、stop、restart、status、logs。独立运行需 flock 和 /proc，日志写入 logs/tokengo.log，建议 logrotate 每日轮转、保留 14 天。systemd 主机可由 root 在独立解压目录运行 `sh install-linux.sh`，默认安装到 /opt/tokengo，数据在 /var/lib/tokengo，环境变量文件 /etc/tokengo.env 应限制为 root 可读。非默认端口请传 READY_URL。升级前关闭独立进程并备份，不允许多个实例同时迁移。
- 恢复目标建议 RPO 24 小时、RTO 1 小时，须按实际数据量验证。每日停写关库，打包 configs/ 和 data/，校验摘要后分离保护密钥和数据库，异地加密保留 30 天。升级失败时停止服务，恢复匹配的程序、Unit（安装器保存 .previous）、配置、数据库和主密钥，执行 systemctl daemon-reload，再启动并验证就绪、登录、模型和密钥。不可直接用旧程序连接已变更的数据库。

工程范围、验收证据与未完成项见 [文档索引](docs/README.md)。

## 函数工具调用

1.7.0 支持在「模型配置 → 供应商模型 → 测试连接」选择「函数工具 · Chat Completions」或「函数工具 · Responses」。测试要求上游返回指定函数的调用 ID、名称和参数，普通文本不算通过。测试可能产生费用，计入配置测试用量。某些模型只支持自动选择工具，可能无法通过指定函数测试。

Trae 等客户端继续使用原来的 Base URL、模型别名和代理密钥。客户端负责提供并执行自定义函数，TokenGo 转发工具定义、调用和结果。服务商和模型须支持所选接口及工具类型。Chat 的 `tools` 使用嵌套的 `function`，Responses 的函数名和参数定义在工具顶层。对明确混用这两种标准格式的函数定义和具名 `tool_choice`，代理按当前接口转换。仅在下述默认推理冲突且验证通过时转换接口，网关不执行外部命令。

以下示例用 OpenAI Python SDK 在客户端运行一个固定的查询函数。将环境变量 TOKENGO_BASE_URL 设为包含 /v1 的代理地址，TOKENGO_KEY 设为代理密钥，TOKENGO_MODEL 设为模型别名。

```python
import json
import os
from openai import OpenAI

client = OpenAI(base_url=os.environ["TOKENGO_BASE_URL"], api_key=os.environ["TOKENGO_KEY"])
model = os.environ["TOKENGO_MODEL"]
messages = [{"role": "user", "content": "查询商品 A 的库存"}]
tools = [{"type": "function", "function": {
    "name": "stock",
    "parameters": {"type": "object", "properties": {"sku": {"type": "string"}},
                   "required": ["sku"], "additionalProperties": False},
}}]
chat = client.chat.completions.create
msg = chat(model=model, messages=messages, tools=tools,
           tool_choice={"type": "function", "function": {"name": "stock"}}).choices[0].message
if not msg.tool_calls:
    raise RuntimeError("模型未返回工具调用")
messages.append(msg)
for call in msg.tool_calls:
    if call.type != "function" or call.function.name != "stock":
        raise ValueError("未知工具")
    args = json.loads(call.function.arguments)
    if args != {"sku": "A"}:
        raise ValueError("商品参数无效")
    messages.append({"role": "tool", "tool_call_id": call.id, "content": '{"stock":12}'})
print(chat(model=model, messages=messages, tools=tools, tool_choice="none").choices[0].message.content)
```

Chat 流式调用时，按 choice 和 tool_call 的 index 分别拼接 arguments，完成后再解析 JSON。并行调用需要逐一回传结果。Responses 接口用 `function_call_output` 回传对应的 `call_id` 和 `output`，按上游要求携带 `previous_response_id` 或完整上下文。每轮请求单独计量，同一请求的自动重试只计一次。

## AI 对话、配置测试与 Token 统计

1. 在用户控制台的「供应商模型」页点击指定行的「测试连接」，选择聊天、Responses 或向量，再点击「开始测试」。服务端使用当前账号已保存的配置向对应供应商发出一次小请求，最长等待 20 秒，可能产生费用。测试成功仅代表本次接口返回了有效内容。上游 401 请更新密钥，403 请核对访问权限和区域，429 请检查额度和频率。
2. 点击统一模型旁的对话图标或进入「AI 对话」。无需创建代理密钥。对话使用 Chat Completions 和流式用量报告，模型需要支持相应参数。Enter 发送，Shift + Enter 换行，可停止生成。仅携带最近 31 轮完整上下文，新建对话、切换模型、刷新或退出后清空。消息发送至所选服务商，TokenGo 不把消息正文和模型回复写入统计表。
3. 在「Token 统计」查看个人输入、输出、总量、失败和缺失用量。管理员可在管理端按用户 ID、别名、服务商和来源查看全站汇总。周期按 UTC 自然日计算，使用刷新按钮更新。保留历史别名，删除配置不删除统计。

4. 在「Token 统计 → 按密钥」查看代理 API 用量，点击密钥进入模型明细。也可从「代理密钥 → 查看用量」进入。只显示密钥编号和截断标签，撤销后仍保留历史。网页对话和配置测试无代理密钥，计入按模型统计。

### 接口与计量范围

新增接口使用登录会话的 Bearer 令牌，外部应用继续用代理密钥访问 /v1。

|接口|参数与行为|
|---|---|
|POST /api/chat|model 为别名，messages 为用户和助手文本消息，流式返回|
|POST /api/models/test|model 为别名，mode 可取 chat、responses、embeddings、tools 或 responses_tools，成功返回 latency_ms 和可选 usage|
|GET /api/usage|days 取 1、7、30、0，默认 7，0 表示全部。page 从 1 开始，每页 20 组，summary 是整个周期的合计|
|GET /api/admin/usage|相同参数，仅管理员可读|

两个统计接口都可传 `group=key` 按用户和代理密钥汇总，或传 `key_id=123` 查看该密钥的模型明细。密钥编号以字符串返回。未传这两个参数时维持原有统计口径。

升级前先备份数据库和 master.key。1.6.0 首次启动自动执行第 4 版迁移，给 calls 表增加密钥编号和截断标签。旧版 API 记录保留在「历史未归属」（`key_id=0`），无法回填具体密钥。

第 2 版迁移新增 calls 表。统计从升级后开始，已路由的 API 请求、对话、配置测试各按一次请求统计。未通过鉴权或找不到别名的请求不计入。管理列表和 GET /v1/models 不产生推理用量。

计量读取服务商 JSON 的 usage 或流式最终用量。1.7.1 起，流式 Chat Completions 和 Completions 会自动向上游请求 `stream_options.include_usage=true`。客户端未请求或关闭该选项时，代理仅内部统计额外的独立用量块。客户端显式开启时保留原始流。若上游明确拒绝自动添加的选项，恢复客户端原选项重试一次。历史未报告用量无法补算。缺失报告、取消、断线或超过单条采集上限（JSON 或单行 SSE 为 4 MiB）时可能缺少用量。缺失与失败可能重叠。后端不估算或重复累加用量，统计写入失败时会记录请求标识，不改变上游返回结果。统计仅供参考，实际费用以服务商账单为准。

### 第三方客户端返回 HTTP 400

在自动补全路径的客户端中选择 OpenAI Chat Completions 格式，填写 `https://你的域名/v1`，完整请求路径应为 `/v1/chat/completions`。模型 ID 填控制台的模型别名，密钥填代理密钥。请用 HTTPS 传输，若密钥已经出现在截图或日志中，立即撤销并重新签发。

控制台的「测试配置 → 聊天」只发送简短消息。若测试成功而第三方报错，先用相同模型、单条短消息、非流式做对照，暂时不传采样参数、输出上限、工具及结构化输出，再逐项恢复。400 和 422 会提示可识别的参数名及修正建议。排查时只需提供请求 ID、状态码和参数名，不要提供密钥和原始请求正文。

对于 Chat Completions 上游明确返回 400 且指出支持的替代名称时，代理保留正整数输出上限，转换 max_tokens 或 max_completion_tokens。若上游明确指出 stream_options 仅适用于流式请求，代理在非流式请求中移除此选项。上述处理每类最多修正一次，以一次逻辑请求计量。不会在流式请求中删除用量选项，不会自动丢弃 temperature、工具定义或对话内容。不能识别的错误仍隐藏原文。上游拒绝记录可按 request_id 在服务日志检索。

### 第三方客户端 HTTP 404

Chat Completions 的 Base URL 填 `https://你的域名/v1`，开启「完整 URL」时填 `https://你的域名/v1/chat/completions`。模型 ID 必须与同一代理密钥调用 `GET /v1/models` 返回的 id 一致。请勿把供应商显示名拼进模型 ID。

1.3.1 对模型列表和常用推理接口兼容重复或缺少的 /v1 以及边界多余斜杠。已认证的 GET /v1 返回模型列表，直接 POST /v1 仅接受含 messages 的聊天请求。其他接口请填写标准路径。

| 响应 error.code 或日志 error_code | 排查位置 |
| --- | --- |
| endpoint_not_found | 检查客户端实际发送的路径与 HTTP 方法 |
| alias_not_found | 当前代理密钥所属账号没有该别名，核对模型列表 |
| model_not_found | 上游明确报告模型不存在或无访问权限，核对上游模型名及授权 |
| upstream_not_found | 已命中别名，上游返回其他 404，核对接口类型、资源 ID 及服务商支持范围 |

通过 X-Request-ID 关联服务端日志。若没有对应记录，检查反向代理是否保留 /v1 前缀、端口和部署版本。

若 Windows 源码构建的 1.3.0 同时出现网页聊天提示「需要管理员权限」和 /v1/chat/completions 返回 404，请升级到 1.3.1 或更新源码并重新编译。旧版会将 CRLF 中的回车符计入部分接口名称。路由清单编译时已嵌入程序，只替换文本文件不会更新运行中的服务。普通账号可聊天，无需授予管理员权限。

### 第三方推理强度报错

从 1.3.2 起，Chat Completions 原样发送 reasoning_effort。如果上游 HTTP 400 明确拒绝这个可选字段，网关只移除该字段，使用同一模型的默认推理强度再试一次。默认强度可能改变推理用量和延迟。响应头 X-TokenGo-Omitted-Parameter 会标明省略的字段。从 1.4.1 起，上游逐个报错时，输出上限改名、移除非流式请求的 stream_options、移除 reasoning_effort 各最多执行一次。常规最多四次上游尝试，统计按一次请求记录。重复报错、字段不在请求中或提示不明确时停止。Responses 接口不做此转换。

### Chat 工具调用自动兼容 Responses（1.10.0）

Trae 仍请求 `/v1/chat/completions`。仅当已省略推理强度，上游 HTTP 400 明确指出函数工具与默认推理冲突且无其他修正提示时，代理才尝试以下流程。

1. 对同一账号、上游地址、模型、上游凭据及项目等请求头，通过 `/responses` 请求固定函数 `tokengo_probe`，校验完成状态、函数名、调用 ID 和参数。探测不带用户对话，不执行函数。探测可能收费，记为单独的配置测试，使用独立请求 ID。成功缓存一小时，失败缓存一分钟，进程重启清空。
2. 验证通过后只额外发送一次转换后的业务请求。调试日志在同一业务请求 ID 下显示 Chat 和 Responses 尝试。响应头 `X-TokenGo-Upstream-Protocol: responses` 标识发生了转换。业务用量归原代理密钥。未通过时返回原 Chat 冲突状态。
3. 支持标准函数定义、工具选择、多工具、文本、用户图片、历史调用及字符串工具结果，输出普通 Chat JSON 或流式 Chat SSE。默认 `store=false`，不依赖服务端保存对话。多候选、非空停止序列、非函数工具和未映射字段不会转换。单个上游 SSE 行和普通响应限制为 16 MiB。通过探测只说明该模型能返回指定函数调用，具体工具、流式和多轮能力仍取决于上游。

可在模型配置中用「函数工具 · Responses」单独验证。手动测试直接访问选定协议，不触发自动转换。

从 1.9.1 起，如果 Chat 函数工具请求收到 HTTP 400，明确报告推理强度冲突且没有指定其他修正方式，代理只省略 `reasoning_effort`，使用同一模型的默认值重试一次。即使此前已从 `minimal` 调整到 `low` 也适用。保持 Chat 接口和工具上下文，响应头 `X-TokenGo-Omitted-Parameter` 标明已省略的字段。若第四次才触发此规则，允许一次最终默认值请求，Chat 合计最多五次。

从 1.8.2 起，Chat 函数工具请求遇到 HTTP 400（1.9.0 同时识别 default 和 requested 两种措辞），错误参数虽然是 `reasoning_effort`，但上游明确要求省略 `temperature` 使用默认采样时，网关仅移除 `temperature` 重试，保留当前推理强度与工具。响应头 `X-TokenGo-Omitted-Parameter` 会标记实际省略的字段。若请求本来就未传该字段或上游重复报错，请核对模型是否支持 Chat 工具调用及 Responses 接口。不会自动切换接口。

从 1.8.1 起，Chat Completions 首次保留客户端的 `reasoning_effort=minimal`。上游 HTTP 400 明确拒绝这个值且没有列出排除 low 的取值范围时，网关先改用 `low` 重试一次。响应头 `X-TokenGo-Reasoning-Effort: low` 表示已调整。low 仍会使用推理 Token。若上游完全不支持这个字段，仍按原规则省略。调试记录可对照原始参数与每次转发值。

从 1.5.1 起，如果 Chat 请求包含函数工具，且上游 HTTP 400 明确提示函数工具与推理冲突并要求设置 `reasoning_effort=none`，网关会显式关闭本次请求的推理并重试，响应头为 `X-TokenGo-Reasoning-Effort: none`。保留工具和消息，不自动切换接口。旧版 Trae 配置可直接传 `"reasoning_effort":"none"` 和 `max_completion_tokens`。省略字段会启用模型默认值。如果需要跨工具轮次保留推理，请先确认模型支持 Responses 接口。

## 个人调试日志（1.9.0）

1. 登录用户端，选择「调试日志 → 开启详细日志 15 分钟」，确认后重新发送请求。
2. 点击「刷新记录」，按请求 ID 筛选并展开各次尝试。查看客户端参数、实际转发参数及上游 JSON 或 SSE 事件。失败记录显示上游 error.message。历史记录中的「已隐藏」无法还原。
3. 点击「关闭并清空」立即停止本人采集。切换标签或退出登录不会立即停止账号采集，到期或重启时自动清空。其他已打开的页面需刷新。

仅登录会话可通过 GET /api/debug 查看本人日志，POST /api/debug 提交 `{"enabled":true}` 或 `{"enabled":false}` 控制采集。代理密钥不能读取日志。个人与管理员的开关、内容权限和记录相互独立。开关操作写审计，正文不写入数据库。

仅采集开启后发往上游的常用 HTTP 推理 POST，不含本地拒绝和 WebSocket。每个进程同时最多开启 32 个个人窗口。每个账号最近 50 次尝试、总计 8 MiB，以先达到的上限为准。每段最多 1 MiB，超大 JSON 省略，SSE 保留前部完整事件。请求头、凭证、文件、二进制、工具 arguments 等敏感字段不展示。请用测试数据并通过 HTTPS 访问。

## 管理员请求调试（1.4.0）

1. 登录管理端，在「用户管理」目标账号旁点击「调试」，或在「请求调试」填写用户 ID。
2. 点击「开启 15 分钟」。默认仅查看脱敏参数和响应结构。需要查看提示词、回复和上游错误详情时，先确认已获授权，勾选「包含对话正文和错误详情」，使用测试数据复现。
3. 在第三方客户端或用户端重新发起请求。请求结束后点击「刷新记录」，按 X-Request-ID 筛选并展开。对照客户端参数、实际转发参数和上游响应。若 reasoning_effort 导致 400 后重试成功，同一个 ID 下可看到第 1 次 400 和第 2 次 200。
4. 结束后点击「关闭并清空」。开关写入操作日志。已在浏览器打开的记录应关闭页面或刷新。

仅管理员可用。每个服务进程同时采集一个用户，记录开启后发往上游的常用 HTTP 推理 POST（聊天、Responses、向量、图像、音频和审核），包括网页聊天与配置测试。仅在进程内保留最近 50 次上游尝试，关闭、到期、切换采集对象或重启即清空。无须修改配置、重启或迁移数据库即可切换。历史请求、网关本地拒绝、WebSocket、文件操作、项目管理和组织管理接口不在采集范围内。

仅采集 JSON 或普通表单字段以及 JSON、SSE 响应。省略请求头、查询串、上传文件及二进制响应。每段采集上限 32 KiB，超大 JSON 省略，SSE 保留可解析的前部事件。已过滤已知凭证字段和常见密钥格式，正文中自由输入的隐私信息无法保证全部识别，请勿输入真实敏感数据或转发原始截图。生产环境使用 HTTPS 并限制管理端访问。
