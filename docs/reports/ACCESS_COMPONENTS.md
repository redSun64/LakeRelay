# Agent Data Studio 账号与空间权限选型

2026 年 12 月 27 日。已在 SQLite 与临时 PostgreSQL 18 上通过模拟身份服务的登录和退出测试。

## 内部用户名密码登录

设置 ADS_LOCAL_LOGIN=1 可开启本地登录，支持和企业登录并用。只启用本地登录时，首次启动通过部署 Secret 提供 ADS_ADMIN_USERNAME 和 ADS_ADMIN_PASSWORD，创建首位平台管理员并加入默认空间。建档后移除初始化凭据。已有管理员的密码不会随部署变量重置。两种登录并用时沿用企业管理员引导。

平台管理员在用户管理中选择「新增用户」，输入用户名、密码和当前空间角色，也可暂不分配空间。新账号没有平台管理权。用户名不区分大小写，密码至少 8 个字符、最多 72 字节，只存 bcrypt 哈希。通过 HTTPS 使用，演示登录只能在内部预览启用。新增用户时可直接选择目标空间和角色。已有账号在「平台用户」的操作菜单中选择「加入工作空间」，只列出未加入的空间。平台管理员可以分配其他空间成员，但查看该空间的业务数据仍须本人有成员资格。

本地账号通过左下角个人菜单修改密码，未加入空间的用户可以从等待页修改。平台管理员可在「平台用户」重置普通本地账号密码。两种操作均使原会话失效。企业统一登录账号的密码由企业身份系统管理。

## 部署与验收工作流

1. 在研发团队的统一登录系统注册机密客户端，启用授权码、PKCE S256 和 openid/profile/email。登记 HTTPS 回调地址，路径为 /auth/callback。反向代理保留外部 Host。
2. 用部署配置注入 ADS_OIDC_ISSUER、ADS_OIDC_CLIENT_ID、ADS_OIDC_REDIRECT_URL。通过现有 Secret 注入 ADS_OIDC_CLIENT_SECRET。ADS_BOOTSTRAP_SUB 填该客户端下首位管理员的 sub，首次登录前配置。该账号首次建档后成为平台管理员和 default 的管理员。之后可移除引导变量。已建档账号不会因修改变量而自动提权。
3. 本地开发默认 ADS_DB_DRIVER=sqlite。完全不配置登录变量时沿用原本的本地访问模式，只适合可信开发环境。启用 OIDC 后，旧共享口令不再授权。网页会话 8 小时，注销只结束本应用会话。企业侧停用后，管理员应同步在此禁用账号。
4. 生产首次启动指定 ADS_DB_DRIVER=postgres，通过 Secret 注入 ADS_DB_DSN，指向空的专用数据库。生产入口要求配置 OIDC 或开启本地登录。首个实例运行 Goose 建表，首次登录重新引导管理员。旧 SQLite 文件、用户和项目不会导入。控制库通过 PostgreSQL 运维工具备份。Dagster、DuckLake 目录与数据文件保持原本的配置，仍需持久化数据卷。
5. 进入侧栏账号菜单创建客户空间，创建者自动获得管理员权限。研发首次登录后复制用户 ID，空间管理员在账号菜单添加成员和指定角色。模拟两名用户，验证空间切换、跨空间拒绝、移除后重新请求、禁用及退出。对每个客户配置独立只读连接并验证 MCP 令牌只能访问对应端点。
6. 自动化验证使用 Linux CGO 环境运行 go test ./...。针对空的临时 PostgreSQL 单独注入 ADS_TEST_POSTGRES 并执行 go test -count=1 -p 1 ./internal/store ./internal/api -run 'TestPostgresControl|TestOIDCLogin|TestLocalPasswordAccess'。测试创建数据，仅使用一次性数据库。真实企业客户端与客户数据范围需要现场联调。

## 建议组合

**Studio 是研发配置数据流、数据源和 MCP 工具的控制台。** 企业用户在 AI 平台登录并调用专家，企业应用持自己的 API 凭据调用 AI 平台的专家 API。两条路径由 AI 平台判定专家访问权限，再由它的后端通过已发布 MCP 端点读取数据。Studio 的人类账号面向研发和空间管理员。 [业务 MCP](../../internal/api/mcp.go#L42)

**企业统一登录和内部账号共用 SCS 会话与空间成员表。** Studio 以 OIDC 的 `(issuer, subject)` 识别账号，保存 `(user_id, workspace_id, role)` 成员关系。开发用 SQLite，生产用 PostgreSQL。成员表是空间角色的来源。 [OIDC 身份标识](https://openid.net/specs/openid-connect-core-1_0.html#ClaimStability) · [现有 API 鉴权](../../internal/api/server.go#L373) · [工作空间路由](../../internal/api/server.go#L424)

| 组件 | 可以直接复用的能力 | 对 Studio 的影响 |
| --- | --- | --- |
| `coreos/go-oidc/v3` + `golang.org/x/oauth2` | OIDC 服务发现、ID Token 校验、授权码兑换和 PKCE 参数。分别为 Apache-2.0 和 BSD-3-Clause | 适合 Go 后端统一做登录回调。Studio 接入时配置回调、校验 state 和 nonce、建立应用会话。上游 v3 分支的 Go 最低版本与当前项目同为 1.25，锁版本时同时核对 OAuth2 依赖的 Go 要求。 [go-oidc](https://github.com/coreos/go-oidc) · [go.mod](https://github.com/coreos/go-oidc/blob/v3/go.mod) · [OAuth2 包](https://pkg.go.dev/golang.org/x/oauth2) |
| `alexedwards/scs/v2` | MIT 的 Go HTTP 服务端会话管理，支持失效、注销和 SQLite/PostgreSQL 存储 | SQLite 示例使用 `mattn/go-sqlite3`，存储实现接收标准 `*sql.DB`。通过统一 SQL 存储适配现有 SQLite 和 PostgreSQL，沿用现有数据库迁移。 [SCS](https://github.com/alexedwards/scs) · [SQLite 存储源码](https://github.com/alexedwards/scs/blob/master/sqlite3store/sqlite3store.go) · [当前 Studio 存储](../../internal/store/store.go#L36) |
| Casbin v3 | 进程内 Go 授权判定 | 按空间管理员和开发者加载固定操作规则。Studio 先查成员关系，再用 Casbin 判断该角色是否允许操作。 [Casbin 概览](https://casbin.apache.org/docs/overview/) |

## 登录与研发成员开通

- 每套部署为 Studio 在已有研发身份系统注册独立 OIDC client。OIDC 客户端和会话管理嵌入 Go 服务。若 AI 平台已有 OIDC 签发能力，可使用它签发给 Studio 的身份令牌。若 AI 平台负责接收企业 SSO 并作为 OIDC 客户端运行，Studio 直接接研发可用的现有签发方。Pocket ID 是独立服务，当前方案依赖已有签发方。 [OIDC 客户端](https://github.com/coreos/go-oidc) · [Pocket ID 安装](https://pocket-id.org/docs/setup/installation)
- 平台运维通过部署变量指定首位管理员，由管理员在网页创建空间。**空间管理员**管理成员和连接、审批发布、签发或吊销端点令牌。**开发者**在授权的空间编写 SQL 工具、试跑和提交发布。已有空间成员通过 OIDC 登录后直达或切换空间。零空间时显示待加入状态，可复制账号 ID 供管理员添加。研发批量开通出现需求时，可按现有身份系统的组映射到空间。 [Grafana 组织角色映射](https://grafana.com/docs/grafana/latest/setup-grafana/configure-access/configure-authentication/generic-oauth/#org-roles-mapping)

## 租户和生产调用

1. 首版让现有工作空间承担租户边界，一个独立授权的数据范围对应一个空间。企业安全生产组和园区安全生产组属于研发组织，同一组可按成员授权负责多个空间。连接、密钥、同步任务、资产、工具、端点、日志和导出都按空间限定。私有化通常开一个默认空间。共享 SaaS 按客户开空间，生产控制库使用 PostgreSQL。 [空间连接查询](../../internal/store/connections.go#L73) · [OWASP 多租户隔离指南](https://cheatsheetseries.owasp.org/cheatsheets/Multi_Tenant_Security_Cheat_Sheet.html)
2. AI 平台在服务端保存客户、专家和已批准的 MCP 端点之间的绑定。每个生产端点要求自己的令牌，AI 平台连接器持有该令牌。Studio 复用现有端点和空间归属校验，只暴露端点发布版本中列出的工具。两端可用请求 ID 关联专家调用和工具审计。此方案需要验证现有 AI 平台连接器支持服务端设置和保存端点凭据。 [MCP 额外令牌校验](../../internal/api/mcp.go#L75) · [发布工具与调用审计](../../internal/api/mcp.go#L177)
3. 同一端点的受众共享其获批数据范围。直连数据库使用仅能读取该客户授权表或视图的只读账号。多个客户共用源库时，由数据库权限限制各自连接能看到的数据。同步入仓按空间配置连接、目标数据和凭据。出入口都根据应用验证的身份和资源归属决定租户范围。 [业务工具执行](../../internal/api/mcp.go#L177) · [直连只读事务](../../internal/direct/direct.go#L240) · [OWASP 多租户隔离指南](https://cheatsheetseries.owasp.org/cheatsheets/Multi_Tenant_Security_Cheat_Sheet.html)

## 接入验收

用两个空间各发布一个最小的问数工具，让 AI 网页和专家 API 分别跑通同一条调用链。验证研发只看到授权空间，AI 连接器凭据仅可访问绑定的端点，直连查询的结果受源库账号限制，日志、导出、SSE 和 Dagster 操作按资源归属校验。撤销空间成员或端点令牌后分别验证权限收回。同步入仓沿用同一空间边界验收。 [Dagster 运行处理器](../../internal/api/dagster.go#L206) · [Studio 事件接口](../../web/src/lib/api.ts#L1053) · [业务 MCP](../../internal/api/mcp.go#L42)
