import { useState, useEffect, useRef } from "react";
import {
  ArrowLeft,
  ChartColumn,
  Copy,
  MessagesSquare,
  Play,
  Plus,
  Save,
  Trash2,
  Table2,
} from "lucide-react";
import { toast } from "sonner";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@/components/ui/table";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { askConfirm } from "@/components/confirm-dialog";
import { api } from "@/lib/api";
import { useStudio } from "@/lib/store";
import { Gallery, handoff, transfer, mapping } from "./Gallery";
import { issue, fields, types, noX, single, fieldLabel, type Chart, type Row } from "./schema";
import { paint } from "./chart";

import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectValue,
  SelectItem,
} from "@/components/ui/select";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";

function FieldSelect({
  value,
  options,
  label,
  change,
}: {
  value: string;
  options: string[];
  label: string;
  change: (v: string) => void;
}) {
  return (
    <Select value={value} onValueChange={change}>
      <SelectTrigger aria-label={label} className="min-w-0 w-full">
        <SelectValue placeholder={label} />
      </SelectTrigger>
      <SelectContent>
        {options.filter(Boolean).map((k) => (
          <SelectItem key={k} value={k}>
            {k}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
const box = "rounded-xl border bg-card p-4 space-y-3 min-w-0";
const muted = "text-xs text-muted-foreground";
function Plot({
  c,
  rows,
  raw = false,
}: {
  c: Chart;
  rows: Row[];
  raw?: boolean;
}) {
  if (raw || c.kind === "table") {
    const keys = (raw ? Object.keys(rows[0] ?? {}) : [c.x, ...c.y]).filter(
      Boolean,
    );
    return (
      <div className="max-h-[330px] overflow-auto">
        <Table className="text-xs">
          <TableHeader>
            <TableRow>
              {keys.map((k) => (
                <TableHead key={k}>{fieldLabel(c, k)}</TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r, i) => (
              <TableRow key={i}>
                {keys.map((k) => (
                  <TableCell key={k}>{String(r[k] ?? "—")}</TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    );
  }
  return <ChartSurface key={c.kind} c={c} rows={rows} />;
}

// Keep imperative chart DOM separate from the React-managed table.
function ChartSurface({ c, rows }: { c: Chart; rows: Row[] }) {
  const el = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const host = el.current!;
    const dispose = paint(host, c, rows);
    return () => {
      dispose?.();
      host.replaceChildren();
    };
  }, [c, rows]);
  const h =
    c.kind === "number"
      ? "min-h-[140px]"
      : c.kind === "gauge"
        ? "h-[240px]"
        : "h-[300px]";
  return <div ref={el} data-chart-host className={`${h} overflow-auto text-xs`} />;
}

export default function Apps() {
  const { workspace: ws, refreshWorkspace, dispatch } = useStudio();
  const tools = ws.tools.filter((t) => t.kind === "sql"),
    apps = ws.charts ?? [];
  const seed = handoff?.workspace === ws.id ? handoff : undefined;
  const [chart, set] = useState<Chart | undefined>(seed?.chart);
  const [tid, toolId] = useState(seed?.chart.toolId || "");
  const [rows, data] = useState<Row[]>(seed?.rows ?? []);
  const [params, input] = useState(JSON.stringify(seed?.input ?? {}, null, 2));
  const [gallery, pick] = useState(false),
    [raw, show] = useState(false),
    [chat, preview] = useState(false),
    [style, format] = useState(false),
    [busy, loading] = useState(false),
    [q, search] = useState("");
  const [error, warn] = useState(""),
    [detail, expand] = useState(false);
  useEffect(() => {
    transfer();
  }, []);
  const tool = tools.find((t) => t.id === tid);
  function choose(id: string) {
    toolId(id);
    data([]);
    warn("");
    show(false);
    format(false);
    input(
      JSON.stringify(
        Object.fromEntries(
          (tools.find((t) => t.id === id)?.params ?? [])
            .filter((p) => p.defaultValue)
            .map((p) => [p.name, p.defaultValue]),
        ),
        null,
        2,
      ),
    );
  }
  async function run() {
    if (!tool) return;
    loading(true);
    warn("");
    data([]);
    try {
      const result = await api.debugTool(ws.id, tool, JSON.parse(params));
      if (!result.rows.length) {
        warn("未返回数据，请检查参数或工具 SQL");
        return;
      }
      data(result.rows);
      if (!chart) pick(true);
      if (result.truncated) toast.info("结果已按工具行数上限截断");
    } catch (e) {
      warn(e instanceof Error ? e.message : String(e));
    } finally {
      loading(false);
    }
  }
  function back() {
    set(undefined);
    choose("");
    pick(false);
  }
  const c = chart;
  const patch = (v: Partial<Chart>) => {
    if (c) set({ ...c, ...v });
    show(false);
  };
  const { keys, numbers } = fields(rows);
  const errorText = c ? issue(c, rows) : "";
  const opts = c?.kind === "table" ? keys : numbers;
  const remaining = opts.filter((k) => k !== c?.x && !c?.y.includes(k));
  const visible = apps.filter((a) =>
    (a.name + " " + tools.find((t) => t.id === a.toolId)?.name)
      .toLowerCase()
      .includes(q.toLowerCase()),
  );
  const controls = (
    <div className="space-y-2">
      {tool && tool.params.length > 0 && (
        <Label className="grid gap-1">
          运行参数 · JSON{" "}
          <span className={muted}>
            {tool.params
              .map((p) => p.name + (p.required ? " *" : ""))
              .join("、")}
          </span>
          <Textarea
            className="min-h-20 font-mono text-xs"
            value={params}
            onChange={(e) => {
              input(e.target.value);
              data([]);
            }}
          />
        </Label>
      )}
      <Button
        size="sm"
        variant={c ? "outline" : "default"}
        disabled={busy || !tool}
        onClick={run}
      >
        <Play />
        {busy ? "运行中…" : rows.length ? "重新运行" : "运行工具"}
      </Button>
      {error && (
        <div role="alert" className="text-destructive break-all">
          {error}
        </div>
      )}
    </div>
  );
  const plot = c && (
    <div className={box}>
      <div className="flex justify-between items-center gap-2">
        <h3 className="font-semibold break-all">{c.name}</h3>
        <span className={muted}>{types[c.kind]}</span>
      </div>
      <Plot c={c} rows={rows} raw={raw} />
    </div>
  );
  return (
    <div className="space-y-4 text-[13px]">
      {!tid ? (
        <>
          <div className="flex justify-between items-center">
            <div>
              <h2 className="font-semibold text-lg">MCP Apps</h2>
              <p className={muted}>
                为 SQL 工具配置交互视图，随 MCP 端点发布。
              </p>
            </div>
            <Button
              onClick={() =>
                tools.length
                  ? choose(tools[0].id)
                  : dispatch({ type: "SET_PAGE", page: "tools" })
              }
            >
              <Plus />
              {tools.length ? "新建应用" : "开发工具"}
            </Button>
          </div>
          <Input
            className="max-w-sm"
            placeholder="搜索应用或工具"
            value={q}
            onChange={(e) => search(e.target.value)}
          />
          <div className="rounded-xl border divide-y">
            {!visible.length && (
              <div className="py-16 text-center text-muted-foreground">
                <ChartColumn className="mx-auto mb-3" />
                {q ? "没有匹配的应用" : "暂无应用，运行 SQL 工具后选择图表类型"}
              </div>
            )}
            {visible.map((a) => {
              const links = ws.endpoints.filter((ep) =>
                ep.appIds.includes(a.id),
              );
              function open(copy = false) {
                choose(a.toolId);
                set(
                  copy
                    ? { ...a, id: "", revision: 0, name: a.name + " 副本" }
                    : a,
                );
              }
              return (
                <div
                  key={a.id}
                  className="flex flex-wrap gap-3 p-4 items-center hover:bg-muted/20"
                >
                  <ChartColumn className="size-5 text-teal-600" />
                  <div className="flex-1 min-w-32">
                    <div className="font-medium break-all">{a.name}</div>
                    <div className={muted}>
                      {tools.find((t) => t.id === a.toolId)?.name} ·{" "}
                      {types[a.kind]} · v{a.revision} ·{" "}
                      {ws.publishedApps?.[a.id] === a.revision
                        ? "已发布"
                        : ws.publishedApps?.[a.id]
                          ? "待更新"
                          : "草稿"}
                    </div>
                  </div>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() =>
                      dispatch({
                        type: "SET_PAGE",
                        page: "endpoints",
                        focus: "apps",
                      })
                    }
                  >
                    {links.length
                      ? "已关联 " + links.length + " 个端点"
                      : "关联端点"}
                  </Button>
                  <Button variant="outline" size="sm" onClick={() => open()}>
                    编辑
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="复制"
                    onClick={() => open(true)}
                  >
                    <Copy />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="删除"
                    onClick={async () => {
                      if (
                        !(await askConfirm({
                          title: "删除 MCP App",
                          description:
                            "确认删除「" + a.name + "」？已发布版本不受影响。",
                          destructive: true,
                        }))
                      )
                        return;
                      try {
                        await api.deleteChart(ws.id, a.id);
                        await refreshWorkspace(ws.id);
                      } catch (e) {
                        toast.error(String(e));
                      }
                    }}
                  >
                    <Trash2 />
                  </Button>
                </div>
              );
            })}
          </div>
        </>
      ) : (
        <>
          <div className="flex items-center flex-wrap gap-2">
            <Button
              variant="outline"
              size="icon"
              disabled={busy}
              aria-label="返回应用列表"
              onClick={back}
            >
              <ArrowLeft />
            </Button>
            <h2 className="text-base font-semibold mr-auto">
              {c?.id ? "编辑" : "创建"} MCP App
            </h2>
            {c && (
              <>
                <Button
                  variant="outline"
                  disabled={!!errorText}
                  onClick={() => {
                    expand(false);
                    preview(true);
                  }}
                >
                  <MessagesSquare />
                  对话预览
                </Button>
                <Button
                  disabled={busy || !!errorText || !c.name.trim()}
                  onClick={async () => {
                    loading(true);
                    try {
                      await api.saveChart(ws.id, c);
                      await refreshWorkspace(ws.id);
                      toast.success(
                        "已保存应用，请在端点与发布中选择应用并发布",
                      );
                      back();
                    } catch (e) {
                      toast.error(String(e));
                    } finally {
                      loading(false);
                    }
                  }}
                >
                  <Save />
                  保存草稿
                </Button>
              </>
            )}
          </div>
          {!c ? (
            <div className={box + " max-w-xl"}>
              <Label className="grid gap-2">
                关联工具
                <Select value={tid} disabled={busy} onValueChange={choose}>
                  <SelectTrigger className="w-full" aria-label="关联工具">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {tools.map((t) => (
                      <SelectItem key={t.id} value={t.id}>
                        {t.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </Label>
              {controls}
              {rows.length > 0 && (
                <>
                  <Button variant="outline" onClick={() => pick(true)}>
                    选择图表类型
                  </Button>
                  <Plot c={{} as Chart} rows={rows} raw />
                </>
              )}
            </div>
          ) : (
            <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_300px] items-start">
              <div className="space-y-3 min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono mr-auto">
                    {tool?.name} · {rows.length} 行
                  </span>
                  <Tabs
                    value={raw ? "data" : "chart"}
                    onValueChange={(v) => show(v === "data")}
                  >
                    <TabsList>
                      <TabsTrigger value="chart">
                        <ChartColumn />
                        图表
                      </TabsTrigger>
                      <TabsTrigger value="data">
                        <Table2 />
                        数据
                      </TabsTrigger>
                    </TabsList>
                  </Tabs>
                </div>
                {rows.length ? (
                  plot
                ) : (
                  <div className={box}>运行工具以获取最新字段和预览数据</div>
                )}
                <div className={box}>
                  <b>工具返回字段</b>
                  <div className="flex flex-wrap gap-2">
                    {keys.map((k) => (
                      <span
                        key={k}
                        className="bg-muted rounded px-2 py-1 font-mono text-xs break-all"
                      >
                        {k} · {numbers.includes(k) ? "数值" : "维度"}
                      </span>
                    ))}
                  </div>
                  {controls}
                </div>
              </div>
              <div className={box}>
                <Label className="grid gap-1">
                  应用名称
                  <Input
                    value={c.name}
                    maxLength={64}
                    onChange={(e) => patch({ name: e.target.value })}
                  />
                </Label>
                <div className="flex justify-between items-center">
                  <b>{types[c.kind]}</b>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={!rows.length}
                    onClick={() => pick(true)}
                  >
                    切换图表
                  </Button>
                </div>
                <div className="flex gap-1 border-t pt-3">
                  <Tabs
                    value={style ? "style" : "fields"}
                    onValueChange={(v) => format(v === "style")}
                  >
                    <TabsList>
                      <TabsTrigger value="fields">字段映射</TabsTrigger>
                      <TabsTrigger value="style">样式</TabsTrigger>
                    </TabsList>
                  </Tabs>
                </div>
                {style ? (
                  <>
                    {c.kind === "table" ? (
                      <div className={muted}>表格按字段顺序展示原始值。</div>
                    ) : (
                      <>
                        <Label className="grid gap-1">
                          单位
                          <Input
                            value={c.unit}
                            maxLength={16}
                            onChange={(e) => patch({ unit: e.target.value })}
                          />
                        </Label>
                        {(c.kind === "line" || c.kind === "area" || c.kind === "combo") && (
                          <Label className="flex gap-2">
                            <Switch
                              checked={c.smooth}
                              onCheckedChange={(v) => patch({ smooth: v })}
                            />
                            平滑曲线
                          </Label>
                        )}
                        {!noX(c.kind) && (
                          <Label className="flex gap-2">
                            <Switch
                              checked={c.labels}
                              onCheckedChange={(v) => patch({ labels: v })}
                            />
                            显示数值标签
                          </Label>
                        )}
                      </>
                    )}
                  </>
                ) : (
                  <>
                    {!noX(c.kind) && (
                      <Label className="grid gap-1">
                        {c.kind === "table"
                          ? "首列"
                          : c.kind === "row"
                            ? "Y 轴 · 分类"
                            : c.kind === "scatter"
                              ? "X 轴 · 数值"
                              : ["line", "area", "bar", "stack", "combo"].includes(c.kind)
                                ? "X 轴 · 维度"
                                : "分类字段"}
                        <FieldSelect
                          label="选择维度"
                          value={c.x}
                          options={Array.from(
                            new Set([c.x, ...(c.kind === "scatter" ? numbers : keys)]),
                          )}
                          change={(x) =>
                            patch({ x, y: c.y.filter((y) => y !== x) })
                          }
                        />
                      </Label>
                    )}
                    <div>
                      {c.kind === "table"
                        ? "其他列"
                        : noX(c.kind)
                          ? "指标 · 最后一行"
                          : c.kind === "row"
                            ? "X 轴 · 指标"
                            : c.kind === "combo"
                              ? "指标（最后一项显示为折线右轴）"
                              : single(c.kind)
                                ? "数值字段"
                                : "Y 轴 · 指标"}
                    </div>
                    {c.y.map((y, i) => (
                      <div key={i} className="flex gap-1 items-center">
                        <FieldSelect
                          label={"字段 " + (i + 1)}
                          value={y}
                          options={[y, ...remaining]}
                          change={(field) =>
                            patch({
                              y: c.y.map((v, j) => (j === i ? field : v)),
                            })
                          }
                        />
                        {(c.y.length > 1 || c.kind === "table") && (
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label="移除字段"
                            onClick={() =>
                              patch({ y: c.y.filter((k) => k !== y) })
                            }
                          >
                            <Trash2 />
                          </Button>
                        )}
                      </div>
                    ))}
                    {remaining.length > 0 &&
                      (!single(c.kind) || !c.y.length) && (
                        <FieldSelect
                          label="＋ 添加字段"
                          value=""
                          options={remaining}
                          change={(field) => patch({ y: [...c.y, field] })}
                        />
                      )}
                    <p className={muted}>
                      按 SQL 返回顺序展示，不进行二次聚合。
                    </p>
                    {errorText && (
                      <div className="text-destructive text-xs">
                        {errorText}
                      </div>
                    )}
                  </>
                )}
              </div>
            </div>
          )}
        </>
      )}
      {gallery && tool && (
        <Gallery
          rows={rows}
          name={tool.name}
          current={c?.kind}
          close={() => pick(false)}
          choose={(kind) => {
            set({
              ...(c || {
                id: "",
                toolId: tid,
                name: tool.name + " · 图表",
                revision: 0,
                smooth: true,
                unit: "",
                labels: false,
              }),
              ...mapping(kind, rows, c),
            });
            pick(false);
            show(false);
            format(false);
          }}
        />
      )}
      {chat && c && (
        <Dialog open onOpenChange={preview}>
          <DialogContent className="sm:max-w-xl max-h-[90vh] overflow-y-auto">
            <DialogHeader>
              <DialogTitle>对话预览</DialogTitle>
              <DialogDescription>
                模拟客户端 · 使用当前工具结果
              </DialogDescription>
            </DialogHeader>
            <div className="bg-muted rounded-xl px-4 py-2 ml-auto">
              查看 {c.name}
            </div>
            <span className={muted}>助手调用了 {tool?.name}</span>
            <div className={box}>
              <b>{c.name}</b>
              <Plot c={c} rows={rows} raw={detail} />
            </div>
            <Button variant="outline" onClick={() => expand(!detail)}>
              {detail ? "返回图表" : "查看原始数据"}
            </Button>
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}
