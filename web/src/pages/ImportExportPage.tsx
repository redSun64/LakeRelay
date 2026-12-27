import { useEffect, useMemo, useRef, useState } from "react";
import {
  AlertTriangle,
  Archive,
  CheckCircle2,
  ChevronDown,
  Download,
  Loader2,
  Package,
  Trash2,
  Upload,
} from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { askConfirm } from "@/components/confirm-dialog";
import { api, bundleDownloadUrl } from "@/lib/api";
import { useStudio } from "@/lib/store";

type IncludeState = {
  connections: boolean;
  syncJobs: boolean;
  cdcJobs: boolean;
  models: boolean;
  modelData: boolean;
  rawAssetData: boolean;
  workflows: boolean;
  tools: boolean;
  endpoints: boolean;
  savedQueries: boolean;
};

type TrimMode = "all" | "sample_10k" | "sample_100k" | "schema";

const MODULE_LABELS: Record<string, string> = {
  connections: "数据源配置",
  syncJobs: "同步任务",
  cdcJobs: "CDC 任务",
  models: "SQL 模型",
  assets: "模型 / 资产数据",
  workflows: "DAG 编排",
  tools: "MCP 工具",
  endpoints: "MCP 端点",
  savedQueries: "已保存查询",
};

const INCLUDE_ITEMS: { key: keyof IncludeState; label: string; desc: string }[] = [
  { key: "connections", label: "数据源配置", desc: "默认脱敏，不含密码与密钥" },
  { key: "syncJobs", label: "同步任务", desc: "dlt 配置、映射与过滤规则" },
  { key: "cdcJobs", label: "CDC 任务", desc: "OLake 配置（不含复制槽状态）" },
  { key: "models", label: "SQL 模型定义", desc: "SQL、物化方式与目录" },
  { key: "modelData", label: "模型数据（Parquet）", desc: "随包导出当前快照，免重跑 dbt" },
  { key: "rawAssetData", label: "原始表数据（Parquet）", desc: "同步 / 导入的贴源表数据" },
  { key: "workflows", label: "DAG 编排", desc: "画布分组与依赖布局" },
  { key: "tools", label: "MCP 工具", desc: "参数化 SQL 工具定义" },
  { key: "endpoints", label: "MCP 端点", desc: "不含 Endpoint Token 明文" },
  { key: "savedQueries", label: "已保存查询", desc: "SQL 编辑器常用查询" },
];

type ExportJob = {
  id: string;
  format: string;
  status: string;
  stage: string;
  currentItem?: string;
  itemsDone: number;
  itemsTotal: number;
  bytesWritten: number;
  estimatedBytes: number;
  fileName: string;
  error?: string;
  createdAt: string;
  expiresAt?: string;
};

type PreviewResult = {
  manifest: {
    formatVersion: string;
    sourceWorkspace: string;
    sourceWorkspaceName: string;
    exportedAt: string;
    counts: Record<string, number>;
    notes?: string[];
  };
  items: Array<{
    module: string;
    name: string;
    action: "create" | "conflict" | "skip";
    reason?: string;
    rowCount?: number;
    sizeBytes?: number;
  }>;
};

function fmtBytes(n?: number): string {
  const v = Number(n || 0);
  if (v <= 0) return "0 B";
  if (v < 1024) return `${v} B`;
  if (v < 1024 * 1024) return `${(v / 1024).toFixed(1)} KB`;
  if (v < 1024 * 1024 * 1024) return `${(v / (1024 * 1024)).toFixed(1)} MB`;
  return `${(v / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export function ImportExportPage() {
  const { workspace, production, refreshWorkspace } = useStudio();

  const [format, setFormat] = useState<"zip" | "yaml" | "toolbox_yaml">("zip");
  const [include, setInclude] = useState<IncludeState>({
    connections: true,
    syncJobs: true,
    cdcJobs: true,
    models: true,
    modelData: true,
    rawAssetData: false,
    workflows: true,
    tools: true,
    endpoints: true,
    savedQueries: true,
  });
  const [tableTrims, setTableTrims] = useState<Record<string, TrimMode>>({});
  const [selectedAssetIds, setSelectedAssetIds] = useState<Record<string, boolean>>({});
  const [exporting, setExporting] = useState(false);
  const [jobs, setJobs] = useState<ExportJob[]>([]);

  const fileRef = useRef<HTMLInputElement>(null);
  const [uploadFile, setUploadFile] = useState<File | null>(null);
  const [previewing, setPreviewing] = useState(false);
  const [preview, setPreview] = useState<PreviewResult | null>(null);
  const [yamlPreview, setYamlPreview] = useState<{
    text: string;
    notes: string[];
    dryRun: { label: string; value: string }[];
  } | null>(null);
  const [conflictMode, setConflictMode] = useState<"skip" | "overwrite" | "rename">("skip");
  const [importData, setImportData] = useState(true);
  const [importing, setImporting] = useState(false);

  const dataAssets = useMemo(() => {
    return workspace.assets.filter((a) => {
      const isModel = a.origin === "sql_model";
      return (isModel && include.modelData) || (!isModel && include.rawAssetData);
    });
  }, [workspace.assets, include.modelData, include.rawAssetData]);

  const chosenAssets = useMemo(
    () => dataAssets.filter((a) => selectedAssetIds[a.id] !== false),
    [dataAssets, selectedAssetIds],
  );

  const estimatedBytes = useMemo(() => {
    return chosenAssets.reduce((sum, a) => {
      const trim = tableTrims[a.id] || "all";
      if (trim === "schema") return sum;
      const fullBytes = Math.round((a.compressedSizeMb || 0) * 1024 * 1024);
      if (trim === "sample_10k" && a.rowCount > 10000) return sum + Math.round((fullBytes * 10000) / a.rowCount);
      if (trim === "sample_100k" && a.rowCount > 100000) return sum + Math.round((fullBytes * 100000) / a.rowCount);
      return sum + fullBytes;
    }, 0);
  }, [chosenAssets, tableTrims]);

  const loadExports = async () => {
    if (!production) return;
    try {
      const res = await api.listBundleExports(workspace.id);
      setJobs(res.exports || []);
    } catch {
      // keep previous list
    }
  };

  useEffect(() => {
    void loadExports();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [production, workspace.id]);

  // Poll while any export job is running so progress bars stay live.
  useEffect(() => {
    if (!production) return;
    const active = jobs.some((j) => j.status === "running" || j.status === "queued");
    if (!active) return;
    const t = window.setInterval(() => void loadExports(), 1200);
    return () => window.clearInterval(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [production, workspace.id, jobs]);

  const handleExport = async () => {
    if (!production) {
      toast.info("迁移包导出与 Parquet 快照仅在生产后端可用");
      return;
    }
    setExporting(true);
    try {
      const tableOptions: Record<string, { mode: "all" | "sample" | "schema"; rowLimit?: number }> = {};
      for (const a of chosenAssets) {
        const trim = tableTrims[a.id] || "all";
        if (trim === "schema") tableOptions[a.id] = { mode: "schema" };
        else if (trim === "sample_10k") tableOptions[a.id] = { mode: "sample", rowLimit: 10000 };
        else if (trim === "sample_100k") tableOptions[a.id] = { mode: "sample", rowLimit: 100000 };
        else tableOptions[a.id] = { mode: "all" };
      }
      const res = await api.exportBundle(workspace.id, {
        format,
        include,
        assetIds: chosenAssets.map((a) => a.id),
        tableOptions,
      });
      if (format === "yaml" || format === "toolbox_yaml") {
        const content = String(res.content || "");
        const fileName = String(res.fileName || `${workspace.slug}.yaml`);
        const blob = new Blob([content], { type: "application/x-yaml;charset=utf-8" });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = fileName;
        a.click();
        URL.revokeObjectURL(url);
        toast.success(`已导出 ${fileName}`);
      } else {
        toast.success("已创建后台导出任务，完成后可直接下载");
        await loadExports();
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setExporting(false);
    }
  };

  const handleFilePicked = async (file: File | null) => {
    setUploadFile(file);
    setPreview(null);
    setYamlPreview(null);
    if (!file) return;
    if (!production) {
      toast.info("迁移包与 YAML 预览导入仅在生产后端可用");
      return;
    }
    if (file.name.toLowerCase().endsWith(".yaml") || file.name.toLowerCase().endsWith(".yml")) {
      setPreviewing(true);
      try {
        const text = await file.text();
        const res = await api.validateYAML(workspace.id, text);
        if (!res.valid) {
          setUploadFile(null);
          toast.error(res.notes?.[0] || "YAML 配置校验未通过");
          return;
        }
        setYamlPreview({ text, notes: res.notes || [], dryRun: res.dryRun || [] });
        toast.success(res.notes?.[0] || "YAML 校验通过，请确认导入");
      } catch (e) {
        setUploadFile(null);
        toast.error(e instanceof Error ? e.message : String(e));
      } finally {
        setPreviewing(false);
      }
      return;
    }
    setPreviewing(true);
    try {
      const res = await api.previewBundleImport(workspace.id, file);
      setPreview(res);
      toast.success(`已解析迁移包（共 ${res.items.length} 项）`);
    } catch (e) {
      setUploadFile(null);
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setPreviewing(false);
    }
  };

  const handleImport = async () => {
    if (!uploadFile || !preview) return;
    const conflictCount = preview.items.filter((i) => i.action === "conflict").length;
    const ok = await askConfirm({
      title: "确认导入迁移包",
      description:
        `来源：${preview.manifest.sourceWorkspaceName || preview.manifest.sourceWorkspace}\n` +
        `共 ${preview.items.length} 项（冲突 ${conflictCount} 项，策略：${conflictMode === "skip" ? "跳过已有" : conflictMode === "overwrite" ? "覆盖更新" : "保留副本"}）。\n` +
        `导入的同步任务、CDC 任务与 DAG 流程默认处于暂停状态，数据源需在导入后补全密码。`,
      confirmLabel: "开始导入",
    });
    if (!ok) return;
    setImporting(true);
    try {
      const res = await api.importBundle(workspace.id, uploadFile, { conflictMode, importData });
      await refreshWorkspace(workspace.id);
      const importedTotal = Object.values(res.imported || {}).reduce((a, b) => a + b, 0);
      const skippedTotal = Object.values(res.skipped || {}).reduce((a, b) => a + b, 0);
      toast.success(`导入完成：成功 ${importedTotal} 项，跳过 ${skippedTotal} 项`);
      if (res.warnings?.length) {
        toast.warning(`有 ${res.warnings.length} 条提醒：${res.warnings[0]}`);
      }
      setUploadFile(null);
      setPreview(null);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setImporting(false);
    }
  };

  const handleApplyYaml = async () => {
    if (!yamlPreview || !uploadFile) return;
    const ok = await askConfirm({
      title: "确认导入 YAML 配置",
      description: `文件：${uploadFile.name}\n校验已通过，确认后将按配置文件内容更新当前工作空间（不含表数据）。`,
      confirmLabel: "确认导入",
    });
    if (!ok) return;
    setImporting(true);
    try {
      await api.applyYAML(workspace.id, { yaml: yamlPreview.text });
      await refreshWorkspace(workspace.id);
      toast.success(`已导入 ${uploadFile.name}`);
      setUploadFile(null);
      setYamlPreview(null);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setImporting(false);
    }
  };

  const sizeMB = estimatedBytes / (1024 * 1024);

  return (
    <div className="space-y-5">
      {/* Export Card */}
          <Card>
            <CardHeader className="pb-3">
              <CardTitle className="flex items-center gap-2 text-[15px]">
                <Package className="h-4 w-4" />
                选择性导出工作空间
              </CardTitle>
              <CardDescription>
                勾选需要导出的配置与表数据；Parquet 文件直接零二次压缩打包，大表自动后台异步导出且支持抽样裁剪。
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
                {INCLUDE_ITEMS.map((item) => (
                  <label
                    key={item.key}
                    className="flex cursor-pointer items-start gap-2.5 rounded-lg border p-2.5 transition-colors hover:bg-muted/35"
                  >
                    <Checkbox
                      className="mt-0.5"
                      checked={include[item.key]}
                      onCheckedChange={(v) => setInclude((prev) => ({ ...prev, [item.key]: Boolean(v) }))}
                    />
                    <span className="min-w-0">
                      <span className="block text-[12.5px] font-medium">{item.label}</span>
                      <span className="block text-[11.5px] text-muted-foreground">{item.desc}</span>
                    </span>
                  </label>
                ))}
              </div>

              {format === "zip" && dataAssets.length > 0 && (
                <Collapsible defaultOpen className="rounded-lg border bg-muted/15 p-3">
                  <CollapsibleTrigger className="flex w-full items-center justify-between text-[12.5px] font-medium">
                    <span>
                      表数据明细与大表裁剪（已选 {chosenAssets.length} / {dataAssets.length} 张 · 预估 {fmtBytes(estimatedBytes)}）
                    </span>
                    <ChevronDown className="h-3.5 w-3.5 transition-transform [[data-state=open]>&]:rotate-180" />
                  </CollapsibleTrigger>
                  <CollapsibleContent className="mt-3">
                    <div className="max-h-64 overflow-y-auto rounded-md border bg-background">
                      <Table>
                        <TableHeader>
                          <TableRow>
                            <TableHead className="w-10">选</TableHead>
                            <TableHead>资产表</TableHead>
                            <TableHead className="w-28 text-right">行数</TableHead>
                            <TableHead className="w-24 text-right">大小</TableHead>
                            <TableHead className="w-40">导出范围</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {dataAssets.map((a) => {
                            const checked = selectedAssetIds[a.id] !== false;
                            const trim = tableTrims[a.id] || "all";
                            return (
                              <TableRow key={a.id}>
                                <TableCell>
                                  <Checkbox
                                    checked={checked}
                                    onCheckedChange={(v) =>
                                      setSelectedAssetIds((prev) => ({ ...prev, [a.id]: Boolean(v) }))
                                    }
                                  />
                                </TableCell>
                                <TableCell className="font-mono text-[12px]">
                                  {a.schema}.{a.name}
                                  <Badge variant="outline" className="ml-2 text-[10px]">
                                    {a.origin === "sql_model" ? "模型" : a.origin}
                                  </Badge>
                                </TableCell>
                                <TableCell className="text-right font-mono text-[12px] tabular-nums">
                                  {(a.rowCount || 0).toLocaleString()}
                                </TableCell>
                                <TableCell className="text-right font-mono text-[12px] tabular-nums">
                                  {fmtBytes((a.compressedSizeMb || 0) * 1024 * 1024)}
                                </TableCell>
                                <TableCell>
                                  <Select
                                    value={trim}
                                    onValueChange={(v) =>
                                      setTableTrims((prev) => ({ ...prev, [a.id]: v as TrimMode }))
                                    }
                                  >
                                    <SelectTrigger className="h-7 text-[11.5px]">
                                      <SelectValue />
                                    </SelectTrigger>
                                    <SelectContent>
                                      <SelectItem value="all">全部数据</SelectItem>
                                      <SelectItem value="sample_10k">前 1 万行</SelectItem>
                                      <SelectItem value="sample_100k">前 10 万行</SelectItem>
                                      <SelectItem value="schema">仅表结构（0 行）</SelectItem>
                                    </SelectContent>
                                  </Select>
                                </TableCell>
                              </TableRow>
                            );
                          })}
                        </TableBody>
                      </Table>
                    </div>
                  </CollapsibleContent>
                </Collapsible>
              )}

              {format === "zip" && sizeMB >= 200 && (
                <div
                  className={`flex items-start gap-2 rounded-lg border px-3 py-2 text-[12px] ${
                    sizeMB >= 2048
                      ? "border-destructive/40 bg-destructive/5 text-destructive"
                      : "border-amber-500/40 bg-amber-500/10 text-amber-800 dark:text-amber-300"
                  }`}
                >
                  <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
                  <span>
                    {sizeMB >= 2048
                      ? `预估包体积 ${fmtBytes(estimatedBytes)} 超过 2 GB，建议对大表启用「前 1 万/10 万行」或「仅表结构」后再导出。`
                      : `预估包体积 ${fmtBytes(estimatedBytes)} 较大，将通过后台异步任务打包并实时显示进度。`}
                  </span>
                </div>
              )}

              <div className="flex flex-wrap items-center justify-between gap-3 border-t pt-3">
                <div className="flex items-center gap-2">
                  <span className="text-[12px] text-muted-foreground">导出格式</span>
                  <Select value={format} onValueChange={(v) => setFormat(v as "zip" | "yaml" | "toolbox_yaml")}>
                    <SelectTrigger className="h-8 w-64 text-[12px]">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="zip">完整迁移包 (.adsbundle.zip)</SelectItem>
                      <SelectItem value="yaml">工作空间配置 YAML (ads.io/v1)</SelectItem>
                      <SelectItem value="toolbox_yaml">MCP 工具 YAML (Toolbox 风格)</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <Button size="sm" disabled={exporting} onClick={() => void handleExport()}>
                  {exporting ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Download className="h-3.5 w-3.5" />}
                  {format === "zip" ? "创建导出包" : "导出 YAML"}
                </Button>
              </div>

              {jobs.length > 0 && (
                <div className="space-y-2 border-t pt-3">
                  <div className="text-[12px] font-medium text-muted-foreground">最近导出任务（保留 24 小时）</div>
                  {jobs.map((j) => {
                    const pct = j.itemsTotal > 0 ? Math.min(100, Math.round((j.itemsDone / j.itemsTotal) * 100)) : 0;
                    return (
                      <div key={j.id} className="space-y-1.5 rounded-lg border px-3 py-2.5 text-[12px]">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            <Archive className="h-3.5 w-3.5 text-muted-foreground" />
                            <span className="font-mono font-medium">{j.fileName}</span>
                            <Badge variant={j.status === "completed" ? "default" : j.status === "failed" ? "destructive" : "outline"}>
                              {j.status === "completed"
                                ? "已完成"
                                : j.status === "running"
                                  ? "打包中"
                                  : j.status === "canceled"
                                    ? "已取消"
                                    : "失败"}
                            </Badge>
                          </div>
                          <div className="flex items-center gap-1.5">
                            {j.status === "completed" && (
                              <Button asChild size="xs" variant="outline">
                                <a href={bundleDownloadUrl(workspace.id, j.id)} download={j.fileName}>
                                  <Download className="h-3 w-3" />
                                  下载 ({fmtBytes(j.bytesWritten)})
                                </a>
                              </Button>
                            )}
                            <Button
                              size="icon-xs"
                              variant="ghost"
                              title={j.status === "running" ? "取消导出" : "删除"}
                              onClick={async () => {
                                await api.deleteBundleExport(workspace.id, j.id);
                                await loadExports();
                              }}
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </Button>
                          </div>
                        </div>
                        {j.status === "running" && (
                          <div className="space-y-1">
                            <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                              <div className="h-full bg-primary transition-all" style={{ width: `${pct}%` }} />
                            </div>
                            <div className="text-[11px] text-muted-foreground tabular-nums">
                              {j.currentItem ? `正在导出 ${j.currentItem} · ` : ""}
                              {j.itemsDone}/{j.itemsTotal} · {fmtBytes(j.bytesWritten)}
                            </div>
                          </div>
                        )}
                        {j.error && <div className="text-[11.5px] text-destructive">{j.error}</div>}
                      </div>
                    );
                  })}
                </div>
              )}
            </CardContent>
          </Card>

          {/* Import Card */}
          <Card>
            <CardHeader className="pb-3">
              <CardTitle className="flex items-center gap-2 text-[15px]">
                <Upload className="h-4 w-4" />
                导入与预览
              </CardTitle>
              <CardDescription>
                上传 .adsbundle.zip 或 .yaml；导入前自动校验 SHA256 与冲突项，先预览再执行。
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-4">
              <input
                ref={fileRef}
                type="file"
                accept=".zip,.yaml,.yml"
                className="hidden"
                onChange={(e) => {
                  const f = e.target.files?.[0] || null;
                  e.target.value = "";
                  void handleFilePicked(f);
                }}
              />
              <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed bg-muted/15 px-4 py-5">
                <div className="space-y-0.5 text-[12.5px]">
                  <div className="font-medium">
                    {uploadFile ? `已选择：${uploadFile.name}（${fmtBytes(uploadFile.size)}）` : "选择迁移包（.adsbundle.zip）或配置文件（.yaml）"}
                  </div>
                  <div className="text-[11.5px] text-muted-foreground">
                    上传后仅做校验与 Diff 预览，不会直接写入数据库。
                  </div>
                </div>
                <Button size="sm" variant="outline" disabled={previewing} onClick={() => fileRef.current?.click()}>
                  {previewing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Upload className="h-3.5 w-3.5" />}
                  选择文件
                </Button>
              </div>

              {yamlPreview && (
                <div className="space-y-3 rounded-lg border bg-muted/15 p-4">
                  <div className="flex items-center gap-2 text-[12.5px] font-medium">
                    <CheckCircle2 className="h-4 w-4 text-emerald-600" />
                    <span>YAML 配置校验通过：{uploadFile?.name}</span>
                  </div>
                  {yamlPreview.dryRun.length > 0 && (
                    <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                      {yamlPreview.dryRun.map((item, idx) => (
                        <div key={`${item.label}-${idx}`} className="rounded-md border bg-card px-3 py-2 text-[12px]">
                          <div className="text-[11px] text-muted-foreground">{item.label}</div>
                          <div className="mt-0.5 font-mono">{item.value}</div>
                        </div>
                      ))}
                    </div>
                  )}
                  {yamlPreview.notes.length > 0 && (
                    <ul className="space-y-1 text-[11.5px] text-muted-foreground">
                      {yamlPreview.notes.map((n, idx) => (
                        <li key={idx}>• {n}</li>
                      ))}
                    </ul>
                  )}
                  <div className="flex justify-end gap-2">
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={importing}
                      onClick={() => {
                        setUploadFile(null);
                        setYamlPreview(null);
                      }}
                    >
                      取消
                    </Button>
                    <Button size="sm" disabled={importing} onClick={() => void handleApplyYaml()}>
                      {importing && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                      确认导入
                    </Button>
                  </div>
                </div>
              )}

              {preview && (
                <div className="space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-[12px]">
                    <div className="flex items-center gap-2">
                      <CheckCircle2 className="h-4 w-4 text-emerald-600" />
                      <span>
                        来自 <span className="font-medium">{preview.manifest.sourceWorkspaceName || preview.manifest.sourceWorkspace}</span>
                        ，共 {preview.items.length} 项
                      </span>
                    </div>
                    <div className="flex flex-wrap items-center gap-3">
                      <label className="flex items-center gap-1.5">
                        <Checkbox checked={importData} onCheckedChange={(v) => setImportData(Boolean(v))} />
                        <span>写入表数据</span>
                      </label>
                      <Select value={conflictMode} onValueChange={(v) => setConflictMode(v as "skip" | "overwrite" | "rename")}>
                        <SelectTrigger className="h-7 w-36 text-[11.5px]">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="skip">冲突：跳过已有</SelectItem>
                          <SelectItem value="overwrite">冲突：覆盖更新</SelectItem>
                          <SelectItem value="rename">冲突：保留副本</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                  </div>

                  <div className="max-h-72 overflow-y-auto rounded-lg border">
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead className="w-32">模块</TableHead>
                          <TableHead>名称</TableHead>
                          <TableHead className="w-24">动作</TableHead>
                          <TableHead className="w-32 text-right">行数 / 大小</TableHead>
                          <TableHead>说明</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {preview.items.map((it, idx) => (
                          <TableRow key={`${it.module}-${it.name}-${idx}`}>
                            <TableCell className="text-[12px] text-muted-foreground">
                              {MODULE_LABELS[it.module] || it.module}
                            </TableCell>
                            <TableCell className="font-mono text-[12px]">{it.name}</TableCell>
                            <TableCell>
                              <Badge variant={it.action === "conflict" ? "outline" : "secondary"}>
                                {it.action === "create" ? "新建" : it.action === "conflict" ? "冲突" : "跳过"}
                              </Badge>
                            </TableCell>
                            <TableCell className="text-right font-mono text-[11.5px] tabular-nums">
                              {it.module === "assets"
                                ? `${(it.rowCount || 0).toLocaleString()} · ${fmtBytes(it.sizeBytes)}`
                                : "-"}
                            </TableCell>
                            <TableCell className="text-[11.5px] text-muted-foreground">{it.reason || "-"}</TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  </div>

                  <div className="flex justify-end gap-2">
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setUploadFile(null);
                        setPreview(null);
                      }}
                    >
                      取消
                    </Button>
                    <Button size="sm" disabled={importing} onClick={() => void handleImport()}>
                      {importing && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                      确认导入
                    </Button>
                  </div>
                </div>
              )}
            </CardContent>
          </Card>
    </div>
  );
}
