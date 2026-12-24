# TokenGo 软件需求规格 1.1
2026-12-24 · draft · 整理负责人 Codex · 评审人待指定 · gateway、platform、web、web-admin

## 目标及影响
将现有多供应商接入服务按 3.22 分层，使同一客户端在已授权的网络环境中使用不同模型。保持前端路径、历史 SQLite 数据、凭证及 HTTP 契约。此次变更影响内部调用、配置、构建和部署。无新业务页面、集中转售额度、计费、商品审批或匿名代理。切换数据库前另行迁移数据。

## 角色、字段和流程
- F01 访客在 / 使用邮箱和 8–72 字节密码，POST /api/register 或 /api/login 返回 token。邮箱去空格并转小写，重复 409，凭证错误 401。会话默认 24 小时，POST /api/logout 后失效。管理员只允许由部署者初始化。
- F02 登录后 GET /api/me 读取 user、models、keys。POST /api/models 接受 ID、Alias、Provider、Name、Key。别名和模型名限 1–100 个 ASCII 字母、数字或 ._:/-。服务商限 OpenAI、DeepSeek、Qwen。同服务商编辑可留空密钥，切换必须替换密钥。DELETE /api/models/:id 后不再路由。
- F03 POST /api/keys 返回一次性展示的 key。应用通过独立 Bearer 凭证访问账户全部模型。DELETE /api/keys/:id 撤销后新请求 401。用户不能通过提交 UserID、Admin 或其他受保护字段操作他人资源。
- F04 GET /v1/models 返回当前账号别名列表。POST /v1/chat/completions、/v1/responses、/v1/embeddings 要求 JSON model，最大 16 MiB。按账户解析别名，替换模型与认证，透传成功正文，SSE 每块刷新；未知模型 404，连接失败 502，供应商错误隐藏正文。断开客户端应取消上游。调用能力及费用由各服务商决定。
- F05 /admin/ 使用管理员登录。GET /api/admin/users?q=&page=1 返回 users、total 和最近 100 条 events。用户每页 20 条，ID 倒序。POST /api/admin/users/:id 接受布尔 Disabled，明确传 false 可恢复。普通用户 403。禁止停用管理员，停用普通用户时清理会话，恢复后需重登。关键写入与成功审计同一事务，失败不得留下部分变更。
- F06 依赖数据库、可读的配置与可写的数据目录。数据库失效时就绪探针 503，存活不依赖外部 AI。端口冲突、错误配置、已有数据库缺主密钥均启动失败。停止时撤销就绪，限时排空，最后关库。

## 验收与变更
保持 /healthz 和初版错误体 error.message、error.type，保留历史 ID 类型、时间、分页和状态码。协议变更另立版本并先审批。用户密码 bcrypt，代理令牌仅存摘要，上游密钥 AES-GCM，禁止记录敏感正文。以 Go 集成测试、双端浏览器回归、16 路并发、模拟 SSE 首包与恢复演练为本地验收依据。真实供应商和其他数据库须单独验收，不从模拟结果推断。
