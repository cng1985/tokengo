# TokenGo 1.1 验收记录

依据《Go 项目结构与开发标准规范》3.22 第 24 节。2026-12-24，Codex 执行。以 6404f25 为兼容基线。此记录不代表产品方批准。

|条款|状态和证据|
|---|---|
|A01–03|平台拆出 config、database、auth、domain、ai、server、response。gateway 按账户、模型接入和代理调用组织，Controller、Resource、Repository 分层。公开业务动作使用类型化入参及泛型响应。Repository 内部私有方法保留实体与错误。原管理列表把用户与日志同时返回，按 A22 继续适配原包体。|
|A04–06|注册、会话、变更、审计在同一连接事务处理。TestAuditRollback 用 SQLite 触发器拒绝成功审计，验证账号、会话、停用状态回滚。TestGateway 覆盖跨账户读写隔离、会话与代理密钥隔离。无跨库原子写入。|
|A07–08|使用显式写入字段，覆盖 Disabled=false、别名唯一、受保护 ID。管理查询 ID 倒序，每页 20，审计 100。历史 API 数字 ID 和全量个人模型列表保留，未做大规模负载验收。|
|A09–10|配置覆盖、无效参数、独立数据库配置测试通过。使用 go-common v0.4.0。旧 SQLite 副本迁移后保留 3 个用户、1 个模型、2 条凭证、14 条事件，旧管理员可登录。scripts/tests/database.py 以 postgres:16-alpine 与 mysql:8.4 临时容器完成迁移、重启验证、账户权限及模型与密钥增删。SQL Server 未实测，不宣称四库验收通过。|
|A11|TestNavigation 验证 SPA 深链接、保留路由、错误方法和缺失资源。/health/live、/health/ready 和 /healthz 实测。浏览器验证两端注册登录、编辑、删除、撤销、启停和审计；OpenAI Node SDK 验证列表、404 和撤销后的 401。真实上游受网络策略限制。|
|A12|Linux amd64、Linux arm64、Windows amd64 交叉编译。Linux amd64 实测解压、校验、五项操作、重复启停及退出码。未在目标 Windows、ARM64 或 systemd 主机运行，CMD、PowerShell 入口待对应主机验收。|
|A13|独立发布包停机后归档配置和数据，恢复到独立目录，撤掉引导管理员变量后通过原账号登录和浏览器回归。未演练生产 systemd 升级失败回切。没有异步任务队列。|
|A14–15|未引入缓存、队列或额外业务。商品样板仅作参考，TokenGo 不实现商品业务。事务与调用样板分别见 TestAuditRollback 和 TestGateway。|
|A16–18|后台路由只在授权组注册，角色从服务端账户获取，每次请求重新读取。普通账号被拒、管理员可操作、撤权后旧会话立即被拒。相同账号状态动作的成功、拒绝和回滚事件均可用 request_id 查询。具体商品审核场景不适用。|
|A19|管理列表只提供可逆启停，禁止物理删除用户或日志，不适用批量删除。|
|A20–21|依据 §1.1 内部重构例外，保留旧页面及流程。补齐需求和图形设计源，未取得初版开发前的评审批准记录，待产品方评审。|
|A22|保留 /api、/v1、/healthz、原字段、状态码和认证方式。新增健康探针和请求标识。未引入替代版本或修改客户端分页协议。|

## 复验
在仓库根目录执行脚本 scripts/build.sh，再运行 go test -race -count=1 -tags nomsgpack ./...、go vet -tags nomsgpack ./... 和 go mod verify。竞态测试需要本机 C 工具链。TestGateway 使用本地模拟供应商检查流式首包、认证替换、错误脱敏、向量响应和重启后的 16 路并发。测试数据只写入独立临时目录。

## 1.2 增量验收
- F07 用户端实测选择模型、多轮上下文、逐段显示、停止生成、清空和手机宽度布局。模拟响应验证中文跨块解码，对话未写入数据库。
- F08 TestChatAndUsage 验证三种接口、上游密钥错误、无效成功体和跨账户访问。浏览器中密钥错误后仍能编辑并重新测试。真实供应商连接仍被开发环境的出站代理拒绝，未消耗真实模型额度。
- F09 TestObserver 检查 SSE 重复事件、中断、缺失用量、超长行及 Responses 嵌套计量。TestChatAndUsage 对账并检查时间过滤、管理员与用户范围。SQLite 旧库升级两次，原表数量不变。MySQL 8.4、PostgreSQL 16 临时容器实测失败请求记录、重启后统计和授权。未测 SQL Server。

## 1.2.1 管理员首次登录
TestAdminFirstRun、TestAdminExistingAccount、TestAdminFileConflict 验证随机密码、权限、自定义目录、注册限制、重启、旧账号兼容、密码重置及文件冲突回滚。Linux 浏览器使用临时数据目录完成首次登录、重启登录、删除文件后重启登录，确认静态路由不可访问密码文件、服务日志无初始密码。Windows 仅交叉编译，目录权限需在部署主机核对。

## 1.2.2 第三方请求错误兼容
保留 /v1 错误的原 HTTP 状态及 error.message、error.type。400/422 增加安全的错误码，识别参数时附加 error.param。TestThirdPartyBadRequest 验证输出上限改名、非流式选项、冲突和二次拒绝停止、流式语义保护、未知正文脱敏、上下文长度、请求标识与去重。OpenAI Node.js SDK 通过本地模拟服务验证成功、400 及统计。未接触用户真实服务或重放用户请求。

## OpenAI v1

- 核对官方规范方法与路径，逐项经本地 HTTP 上游检查授权头、方法及路径。未知路径和跨权限访问应拒绝。
- 使用不同用户、普通密钥、项目密钥与管理密钥验证模型发现、别名冲突、无模型路由和凭证隔离。
- 验证重复表单字段、文件完整性、206 分段下载、204 删除、SSE 刷新、Realtime 与 Responses WebSocket 双向消息、令牌统计。
- 用官方 SDK 对本地模拟上游验证模型发现、文本、图像、音频、嵌入、审核、文件与 Responses 读取。生产验收需另行验证服务商支持范围和权限。

安装 Python openai 包后可运行 `go test -count=1 -tags nomsgpack,sdk ./internal/modules/gateway -run TestPythonSDK`，测试自动启动本地网关和模拟上游。

## 第三方客户端 404

- 使用 TestClientBaseURL 验证标准、缺失或重复版本号、多余斜杠、直接向 /v1 提交 messages 的聊天请求。每次只向标准上游路径发送一次请求。
- 验证无效会话和未配置别名不访问上游，路径、别名和两类上游 404 携带可关联的请求 ID 与错误码。未知上游正文不可泄漏。
- 使用 CRLF 版 routes.txt 执行网关与 SDK 测试。普通账号 /api/chat 和外部 /v1/chat/completions 均可调用同一模型，管理端接口继续要求管理员。

## 第三方推理强度兼容

- 运行 TestReasoningEffort。检查首次原样发送，明确 400 拒绝后仅移除 reasoning_effort，保留工具、消息、流式设置和输出上限。成功后检查响应头、SSE 结束标志和单次用量。
- 验证支持该参数、错误归属不明、内容过滤、必填参数、422、429 和 Responses 均不重试。第二次被拒后停止。
