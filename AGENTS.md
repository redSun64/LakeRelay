# LakeRelay

## 前端组件复用（强制）

所有前端任务，包括新页面、局部修复、原型转正式页面、弹窗和动态生成的表单，都必须遵守以下规则。

- 写代码前先查 `web/src/components/ui/`、`web/src/components/` 和相邻业务页面，使用项目已有组件、变体、尺寸和主题令牌。
- 下拉框使用项目的 Select、SelectTrigger、SelectValue、SelectContent、SelectItem。按钮、输入、开关、标签页、对话框、表格等分别复用 Button、Input、Textarea、Checkbox、Switch、Tabs、Dialog、Table 等。删除确认复用 askConfirm。
- 业务页面禁止直接写原生 select、option、button、input、textarea 等交互控件。禁止用 div、手写样式或直接调用底层库绕过已有组件。复用已有组件组合业务控件，缺少通用能力时先扩展共享组件。
- 宿主外的独立 MCP 沙箱与工作台分开构建。不能共享 React 组件时，在独立运行时集中实现并说明原因。工作台内的编辑器和对话预览仍须复用项目组件。
- 提交前检查本次所有变更中的控件，包括空状态、弹窗、菜单和条件分支。在 web 目录运行 `node --test tests/*.test.mjs` 和 `pnpm build`，在浏览器实际展开下拉框并验证选择、键盘和结果联动。自动检查只覆盖部分规则，不能替代人工检查。
