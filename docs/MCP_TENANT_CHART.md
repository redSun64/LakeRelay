# MCP 直连隔离与图表导出

## 部署

1. 在 ADS 服务端密钥配置中设置 `ADS_MCP_IDENTITY_SECRET`（至少 32 字节随机密钥，每个环境单独生成），不要写进前端或 Git。两端时钟要同步。
2. 在 Geek AI 的 **MCP 连接器配置页面** 编辑对应的 HTTP 连接器，开启「动态身份请求头」：
   - 选择对应的身份提供方（IdP）；
   - 配置请求头映射（默认 `X-Tenant-Id → 租户 ID`、`X-Identity-Assertion → 签名断言`，可按需自定义头名）；
   - 填写与 ADS `ADS_MCP_IDENTITY_SECRET` 一致的签名密钥（加密保存、不回显）。
   - 无需再配置 `ADS_MCP_ENDPOINTS` / `ADS_MCP_PROVIDER_ID` / `ADS_MCP_HEADER_MAP` / `ADS_MCP_IDENTITY_SECRET` 环境变量。反向代理保留路径和配置的身份请求头。
3. 使用 OIDC 自动创建的租户工作空间。服务端每次检查成员及身份提供方，取已保存的 tenantClaimValue。仅适用于该值就是数据表租户键的空间。使用 tenantMap、手工空间或多租户共用一个 Geek AI 空间时先核对映射，不要把工作空间 UUID 当作租户号。
4. 在 ADS 的 MySQL 直连连接开启 MCP 租户隔离，测试并自动探测。确认默认字段、别名、各表覆盖和公共表后保存。运行时只读取被引用表的最新字段。多个匹配、缺失字段、跨库或无法解析时拒绝。公共表可被所有租户读取。使用仅有目标业务库只读权限的数据库账号，视图需事先确认租户归属与聚合边界。
5. ADS 内登录用户的编辑、测试和预览仍能看到数据库账号可访问的全部记录。仅向可信开发人员开放。仓库资产、同步与管理入口不受此策略保护。
6. 在 MCP 端点的 MCP Apps 页签关联图表，按需开启查询定义导出并发布。该授权会向接收方提供实际库名和包含业务参数的 SQL。历史快照不会因后续关闭而被删除。此前没有导出元数据的旧消息需要重新查询。

## 端点的租户身份映射

在「端点与发布」中，授权了租户隔离直连工具的端点会显示「租户身份映射」。默认请求头为 `X-Tenant-Id` 和 `X-Identity-Assertion`。旧版本沿用这两个名称。保存映射只更新草稿，重新发布才替换当前映射。数据源隔离规则仍在请求时读取。

自定义请求头时，除端点允许列表外，在 Geek AI 运行进程和 Web 服务的 `ADS_MCP_HEADER_MAP` 设置按完整 URL 匹配的 JSON，例如

```json
{"https://ads.example.org/mcp/default/demo":{"tenantHeader":"X-Org","signatureHeader":"X-Proof"}}
```

调用方对时间戳、用户 ID、租户 ID 和请求路径按此顺序用换行符连接，使用共享密钥计算 HMAC-SHA256。签名请求头是 `秒级时间戳.用户ID.十六进制签名`。请求路径必须与 ADS 实际收到的转义路径一致。自定义名称不会改变签名内容。注意：第二段是 `userId` 而非随机 nonce，服务端允许同一用户在时间窗口（`[-90s, +10s]`）内并发发起多个请求，防重放边界依赖 HTTPS 传输与短时间窗。

单租户端点可以选择固定租户。它需要端点令牌，无需签名配置。不要将固定租户端点加入 Geek AI 动态签名允许列表。所有能使用此令牌的用户都会获得相同的租户数据。

「测试映射」检查当前表单、签名密钥是否配置以及实时库表字段，不会保存或执行工具查询。发布对所有受保护工具再做检查，最多枚举每个 SQL 模板的 8 个条件块，超出上限时拒绝发布。实际调用还会验证签名和运行时字段。

## 业务接入

ADS 后端在开启 `chartExport` 的端点上，会在 MCP `CallToolResult._meta.chartExport` 直接返回精简三字段 `{ database, sql, option }`（不含主题/颜色/动画等默认样式；纯表格或空结果不生成 `option`）。

业务侧通过 Geek AI 开放接口直接获取（无需渲染 iframe、无需点击按钮）：

```js
const { items } = await api.get(`/api/conversations/${convId}/messages/${msgId}/mcp-apps?include=meta`)
const chart = items.find((item) => item.meta?.chartExport)
if (chart) {
  const { database, sql, option } = chart.meta.chartExport
  // 业务侧可直接 echarts.setOption(option) 或保存物化
}
```

通过 Geek AI 签名嵌入链接（`/embed/mcp-apps`）接入时，嵌入页外层壳在存在扩展 `_meta` 时显示「导出数据」按钮，同时支持父页面主动发 `{ type: "geek-ai:get-mcp-app-meta" }` 拉取。父页面监听消息并同时校验消息来源窗口和 Geek AI 的 origin：

```js
window.addEventListener("message", (event) => {
  if (event.origin !== geekOrigin || event.source !== frame.contentWindow) return
  if (event.data?.type !== "geek-ai:mcp-app-meta") return
  const chartExport = event.data.meta?.chartExport
  if (!chartExport) return
  const { database, sql, option } = chartExport
  saveChart({ database, sql, option })
})
```

option 包含当前展示的数据。纯表格视图不提供 ECharts 导出。指标卡用标题和数值表达，函数型 formatter 不会随 JSON 传输。SQL 为系统附加租户过滤之前的业务查询，不能作为可信命令执行。业务侧如需刷新，必须自行校验数据源及查询权限并重新应用租户过滤。业务系统不需要 ADS 地址和令牌。
