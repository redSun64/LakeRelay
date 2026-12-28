// Load Papa before Monaco registers an AMD loader, otherwise the UMD export is empty.
import Papa from "papaparse";
import { useMemo, useRef, useState } from "react";
import { AlertCircle, ChevronDown, ListChecks, Loader2, UploadCloud, X } from "lucide-react";
import { toast } from "sonner";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { askConfirm } from "@/components/confirm-dialog";
import {
  notifyBackgroundTasksChanged,
  openBackgroundTasksDrawer,
} from "@/components/export-tasks-drawer";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Head, Grid, Pick, useDesk } from "@/components/workbench";
import { id, validName } from "@/lib/query";
import { api } from "@/lib/api";
import { useStudio } from "@/lib/store";
import type { ColumnSchema, DataAsset } from "@/types/studio";

type Sheet = {
  sheet: string;
  headers: string[];
  columns: ColumnSchema[];
  rows: Record<string, string | number | boolean | null>[];
  rowCount: number;
  columnCount: number;
};

type ImportPhase = "idle" | "uploading" | "parsing" | "submitting";

const PROD_TYPES = ["VARCHAR", "BIGINT", "DOUBLE", "BOOLEAN", "DATE", "TIMESTAMP"];

export function ImportPage() {
  const { w, go, patch } = useDesk();
  const { production } = useStudio();
  const [sheets, set] = useState<Sheet[]>([]),
    [idx, select] = useState("0"),
    [name, rename] = useState(""),
    [columns, setColumns] = useState<ColumnSchema[]>([]),
    [mode, change] = useState("new"),
    [phase, setPhase] = useState<ImportPhase>("idle"),
    [uploadPct, setUploadPct] = useState(0),
    [uploadId, setUploadId] = useState(""),
    [errorMsg, setErrorMsg] = useState(""),
    [activeFile, setActiveFile] = useState<File | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const busy = phase !== "idle";

  const destinations = w.connections.filter(
    (c) => c.role === "destination" && (c.kind === "duckdb" || c.status !== "standby"),
  );
  const [selectedDestId, setSelectedDestId] = useState("");
  const dest =
    destinations.find((c) => c.id === selectedDestId) ??
    destinations.find((c) => c.isDefaultDestination) ??
    destinations[0];

  function choose(list: Sheet[], k: string) {
    select(k);
    setColumns((list[+k]?.columns ?? []).map((c) => ({ ...c })));
    setErrorMsg("");
  }

  function resetSelection() {
    abortRef.current?.abort();
    abortRef.current = null;
    set([]);
    setColumns([]);
    setActiveFile(null);
    setUploadId("");
    setUploadPct(0);
    setErrorMsg("");
    setPhase("idle");
  }

  function localParse(file: File, rawSheets: { sheet: string; data: unknown[][] }[]): Sheet[] {
    const list: Sheet[] = [];
    if (!rawSheets.length || rawSheets.some((s) => s.data.length > 1001 || s.data.some((row) => row.length > 80)))
      throw Error("每张表最多 1000 行数据、80 列");
    for (const s of rawSheets) {
      const first = Array.from(s.data[0] ?? [], (x, i) => String(x ?? "col_" + (i + 1)).trim() || "col_" + (i + 1));
      const data = s.data.slice(1);
      const cols: ColumnSchema[] = first.map((header, i) => {
        const values = data.map((row) => row[i]).filter((x) => x != null && x !== "");
        return {
          name: header,
          type:
            values.length && values.every((x) => /^-?(0|[1-9]\d*)(\.\d+)?$/.test(String(x))) ? "NUMBER" : "TEXT",
          nullable: true,
        };
      });
      const rows = data.map((row) =>
        Object.fromEntries(
          cols.map(({ name: header, type }, i) => {
            const v = row[i];
            return [
              header,
              v == null || v === ""
                ? null
                : v instanceof Date
                  ? v.toISOString()
                  : type === "NUMBER"
                    ? Number(v)
                    : String(v),
            ];
          }),
        ),
      );
      list.push({
        sheet: s.sheet,
        headers: first,
        columns: cols,
        rows,
        rowCount: rows.length,
        columnCount: first.length,
      });
    }
    return list;
  }

  async function read(file?: File) {
    if (!file || busy) return;
    set([]);
    setUploadId("");
    setErrorMsg("");
    setUploadPct(0);
    setActiveFile(file);
    try {
      let list: Sheet[];
      if (production) {
        const ac = new AbortController();
        abortRef.current = ac;
        setPhase("uploading");
        const preview = await api.previewImport(w.id, file, {
          signal: ac.signal,
          onProgress: (pct) => setUploadPct(pct),
          onUploaded: () => setPhase("parsing"),
        });
        abortRef.current = null;
        setUploadId(preview.uploadId ?? "");
        list = preview.sheets.map((s) => ({
          sheet: s.name,
          headers: s.headers,
          columns: s.columns.map((c) => ({ name: c.name, type: c.type, nullable: c.nullable ?? true })),
          rows: s.rows,
          rowCount: s.rowCount,
          columnCount: s.columnCount,
        }));
      } else {
        setPhase("parsing");
        if (file.size > 2e6) throw Error("原型支持 2 MB 以内的文件");
        let raw: { sheet: string; data: unknown[][] }[];
        if (/\.xlsx$/i.test(file.name)) raw = await (await import("read-excel-file/browser")).default(file);
        else if (/\.csv$/i.test(file.name)) {
          const r = Papa.parse<string[]>(await file.text(), { skipEmptyLines: "greedy" });
          if (r.errors.some((e) => e.type === "Quotes")) throw Error(r.errors[0].message);
          raw = [{ sheet: file.name, data: r.data }];
        } else throw Error("请选择 CSV 或 XLSX");
        list = localParse(file, raw);
      }
      if (!list.length) throw Error("文件为空");
      set(list);
      choose(list, "0");
      rename("imp_" + file.name.replace(/\.[^.]+$/, "").replace(/[^\p{L}\d_]/gu, "_"));
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") {
        toast.info("已取消上传");
      } else {
        const msg = e instanceof Error ? e.message : String(e);
        setErrorMsg(msg);
      }
    } finally {
      abortRef.current = null;
      setPhase("idle");
    }
  }

  const sheet = sheets[+idx];
  const headers = sheet?.headers ?? [];
  // Map preview rows to current column names/order so column renames stay visible.
  const rows =
    sheet?.rows.map((row) =>
      Object.fromEntries(columns.map((c, i) => [c.name, row[headers[i] ?? c.name] ?? row[c.name] ?? null])),
    ) ?? [];

  const old = w.assets.find(
    (a) => a.connectionId === dest?.id && a.name.toLowerCase() === name.toLowerCase(),
  );
  const typeOptions: [string, string][] = (production ? PROD_TYPES : ["TEXT", "NUMBER"]).map((t) => [t, t]);

  // Real-time client-side validation to avoid round-trip surprises.
  const validationError = useMemo(() => {
    if (!sheet) return "";
    if (!dest) return "未找到可用的目标存储介质";
    if (!validName(name)) return "表名需以字母或下划线开头，仅包含字母、数字、下划线";
    if (!columns.length || columns.some((h) => !h.name.trim())) return "存在空的列名，请补充完整";
    if (new Set(columns.map((h) => h.name.trim().toLowerCase())).size !== columns.length)
      return "存在重复列名，请修正";
    if (mode === "new" && old) return `表「${name}」已存在，请更换表名或切换为「追加 / 覆盖」`;
    if (mode !== "new" && !old) return `目标表「${name}」不存在，无法${mode === "append" ? "追加" : "覆盖"}`;
    if (old && mode !== "new" && old.origin !== "file")
      return `「${name}」不是文件导入表，不能执行${mode === "append" ? "追加" : "覆盖"}`;
    if (old && mode === "append") {
      if (old.columns.length !== columns.length)
        return `追加字段数量不一致（目标表 ${old.columns.length} 列，当前 ${columns.length} 列）`;
      for (let i = 0; i < columns.length; i++) {
        const a = old.columns[i];
        const b = columns[i];
        if (a.name !== b.name.trim() || a.type.toUpperCase() !== b.type.toUpperCase()) {
          return `第 ${i + 1} 列与目标表不一致：目标 ${a.name}(${a.type})，当前 ${b.name}(${b.type})`;
        }
      }
    }
    return "";
  }, [sheet, dest, name, columns, mode, old]);

  async function save() {
    if (!sheet || !dest) return;
    if (validationError) {
      setErrorMsg(validationError);
      return;
    }
    setErrorMsg("");
    if (production) {
      if (!uploadId && !activeFile) {
        setErrorMsg("请重新选择文件");
        return;
      }
      if (
        mode === "replace" &&
        !(await askConfirm({
          title: "覆盖已有导入表",
          description: `将使用新文件覆盖「${name}」并生成新快照版本，确认继续？`,
          confirmLabel: "确认覆盖",
          destructive: true,
        }))
      )
        return;
      setPhase("submitting");
      try {
        const form = new FormData();
        if (uploadId) {
          form.append("uploadId", uploadId);
        } else if (activeFile) {
          form.append("file", activeFile, activeFile.name);
        }
        form.append("sheet", sheet.sheet);
        form.append("table", name);
        form.append("mode", mode);
        form.append("columns", JSON.stringify(columns.map((c) => ({ name: c.name.trim(), type: c.type }))));
        form.append("async", "1");
        const job = await api.importFileAsync(w.id, form);
        toast.success(`已提交后台导入：${job.table}`);
        notifyBackgroundTasksChanged();
        openBackgroundTasksDrawer("import");
        resetSelection();
      } catch (e) {
        const err = e as Error & { status?: number };
        if (err.status === 410) {
          setUploadId("");
          setErrorMsg("服务端暂存文件已过期，请重新拖入或选择该文件。");
        } else {
          setErrorMsg(err.message || String(e));
        }
      } finally {
        setPhase("idle");
      }
      return;
    }
    const sampleRows = mode === "append" ? [...(old?.sampleRows ?? []), ...rows] : rows;
    if (sampleRows.length > 1000 || JSON.stringify(sampleRows).length > 600000)
      return setErrorMsg("请缩小样本至 1000 行、60 万字符以内");
    if (
      mode === "replace" &&
      !(await askConfirm({
        title: "覆盖本地数据",
        description: `覆盖「${name}」的全部本地数据？`,
        confirmLabel: "覆盖",
        destructive: true,
      }))
    )
      return;
    const a: DataAsset = {
      id: old?.id ?? id(),
      description: old?.description,
      name,
      schema: dest.schema || "main",
      connectionId: dest.id,
      storageEngine: dest.kind,
      dialect: dest.dialect,
      origin: "file",
      rowCount: sampleRows.length,
      rawSizeMb: 0,
      compressedSizeMb: 0,
      freshnessLabel: "刚刚",
      hasMetaColumns: false,
      columns,
      sampleRows,
    };
    patch({ assets: [a, ...w.assets.filter((x) => x.id !== a.id)] });
    go("catalog", a.id);
    toast.success("已导入 " + rows.length + " 行");
  }

  return (
    <>
      <Head
        title="导入文件"
        description={
          production
            ? "上传 CSV 或 Excel (.xlsx) 后只需一次传输即可校验并提交后台导入，可在右上角「后台任务」随时查看进度。"
            : "上传 CSV 或 Excel (.xlsx) 直接写入平台内置存储（仅在浏览器保存非敏感样本）。"
        }
      >
        <div className="flex items-center gap-2">
          {production && (
            <Button size="sm" variant="outline" onClick={() => openBackgroundTasksDrawer("import")}>
              <ListChecks className="h-3.5 w-3.5" />
              后台任务
            </Button>
          )}
          <Button size="sm" variant="outline" onClick={() => go("catalog")}>
            查看数据目录
          </Button>
        </div>
      </Head>
      <div className="mx-auto max-w-4xl space-y-5">
        <div
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            read(e.dataTransfer.files[0]);
          }}
          className="relative rounded-xl border border-dashed bg-muted/25 transition-colors hover:bg-muted/45"
        >
          <label className="flex cursor-pointer flex-col items-center gap-3 p-8">
            {phase === "uploading" || phase === "parsing" ? (
              <Loader2 className="h-6 w-6 animate-spin text-teal-600" />
            ) : (
              <UploadCloud className="h-6 w-6 text-teal-600" />
            )}
            <span className="text-sm font-medium">
              {phase === "uploading"
                ? `正在上传 ${activeFile?.name ?? ""}（${uploadPct}%）`
                : phase === "parsing"
                  ? "服务端正在解析与推断列类型…"
                  : activeFile && sheet
                    ? `已就绪：${activeFile.name}（点击或拖入可更换）`
                    : "选择或拖入 CSV、Excel (.xlsx)"}
            </span>
            {(phase === "uploading" || phase === "parsing") && (
              <div className="w-full max-w-xs space-y-1.5">
                <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                  <div
                    className="h-full bg-teal-600 transition-all duration-150"
                    style={{ width: `${phase === "parsing" ? 100 : Math.max(uploadPct, 4)}%` }}
                  />
                </div>
              </div>
            )}
            <span className="sub tabular-nums">
              {production
                ? "仅上传一次 · 提交后在后台发布至 DuckLake · 最多 20 MB · 请使用非敏感样本"
                : "仅在本浏览器保存 · 最多 2 MB / 1000 行 · 请使用非敏感样本"}
            </span>
            <Input
              type="file"
              className="sr-only"
              accept=".xlsx,.csv"
              disabled={busy}
              onChange={(e) => {
                read(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
          </label>
          {phase === "uploading" && (
            <Button
              type="button"
              size="xs"
              variant="outline"
              className="absolute right-3 top-3"
              onClick={() => abortRef.current?.abort()}
            >
              <X className="h-3 w-3" />
              取消上传
            </Button>
          )}
        </div>

        {errorMsg && (
          <div className="flex items-start gap-2 rounded-lg border border-destructive/40 bg-destructive/10 px-3.5 py-2.5 text-[12.5px] text-destructive">
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
            <div className="min-w-0 flex-1 whitespace-pre-wrap break-words">{errorMsg}</div>
            <button
              type="button"
              aria-label="关闭错误提示"
              onClick={() => setErrorMsg("")}
              className="shrink-0 opacity-70 hover:opacity-100"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        )}

        {sheets.length > 0 && (
          <>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <label className="space-y-1 text-[12px] text-muted-foreground">
                <span>工作表</span>
                <Pick
                  label="工作表"
                  value={idx}
                  options={sheets.map((s, i) => [String(i), s.sheet])}
                  onChange={(k) => choose(sheets, k)}
                />
              </label>
              <label className="space-y-1 text-[12px] text-muted-foreground">
                <span>目标存储介质</span>
                <Pick
                  label="目标存储介质"
                  value={dest?.id ?? ""}
                  options={destinations.map((d) => [d.id, d.name + (d.isDefaultDestination ? "（默认）" : "")])}
                  onChange={setSelectedDestId}
                />
              </label>
              <label className="space-y-1 text-[12px] text-muted-foreground">
                <span>目标表名</span>
                <Input value={name} onChange={(e) => rename(e.target.value)} />
              </label>
              <label className="space-y-1 text-[12px] text-muted-foreground">
                <span>写入方式</span>
                <Pick
                  label="写入方式"
                  value={mode}
                  onChange={change}
                  options={[
                    ["new", "新建"],
                    ["append", "追加"],
                    ["replace", "覆盖"],
                  ]}
                />
              </label>
            </div>

            {validationError && !errorMsg && (
              <div className="flex items-center gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3.5 py-2 text-[12px] text-amber-800 dark:text-amber-200">
                <AlertCircle className="h-3.5 w-3.5 shrink-0" />
                <span>{validationError}</span>
              </div>
            )}

            <Collapsible defaultOpen>
              <CollapsibleTrigger className="flex items-center gap-1.5 text-[12.5px] font-medium text-foreground">
                <ChevronDown className="h-3.5 w-3.5 transition-transform [[data-state=closed]>&]:-rotate-90" />
                调整列名与类型（类型修正）
              </CollapsibleTrigger>
              <CollapsibleContent>
                <div className="mt-2 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                  {columns.map((col, i) => (
                    <div key={i} className="flex gap-2">
                      <Input
                        value={col.name}
                        aria-label={`列名 ${i + 1}`}
                        onChange={(e) =>
                          setColumns(
                            columns.map((v, j) => (i === j ? { ...v, name: e.target.value } : v)),
                          )
                        }
                      />
                      <div className="w-32 shrink-0">
                        <Pick
                          label={`类型 ${col.name}`}
                          value={col.type}
                          options={typeOptions}
                          onChange={(v) =>
                            setColumns(columns.map((c, j) => (j === i ? { ...c, type: v } : c)))
                          }
                        />
                      </div>
                    </div>
                  ))}
                </div>
              </CollapsibleContent>
            </Collapsible>
            <Grid columns={columns} rows={rows} />
            <div className="flex items-center justify-between gap-2">
              <span className="text-[12px] text-muted-foreground tabular-nums">
                共 {sheet?.rowCount ?? rows.length} 行 · {columns.length} 列（预览前 100 行）
              </span>
              <div className="flex items-center gap-2">
                <Button variant="ghost" size="sm" disabled={busy} onClick={resetSelection}>
                  重置
                </Button>
                <Button
                  disabled={!rows.length || !dest || busy || Boolean(validationError)}
                  onClick={() => void save()}
                >
                  {phase === "submitting" && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                  {phase === "submitting" ? "正在提交…" : production ? "提交后台导入" : "确认导入"}
                </Button>
              </div>
            </div>
          </>
        )}
      </div>
    </>
  );
}
