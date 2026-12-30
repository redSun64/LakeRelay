import { useState } from "react";
import { Check, ArrowRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  types,
  groups,
  fields,
  noX,
  single,
  type Chart,
  type Row,
  type Kind,
} from "./schema";

type Session = {
  workspace: string;
  chart: Chart;
  rows: Row[];
  input: Record<string, unknown>;
};
export let handoff: Session | undefined;
export function transfer(s?: Session) {
  handoff = s;
}

export function mapping(k: Kind, rows: Row[], old?: Chart) {
  const { keys, numbers } = fields(rows);
  let x =
    old?.x && keys.includes(old.x)
      ? old.x
      : keys.find((v) => !numbers.includes(v)) || keys[0] || "";
  if (noX(k)) x = "";
  if (k === "scatter") {
    x = old?.x && numbers.includes(old.x) ? old.x : numbers[0] || "";
  }
  const options = (k === "table" ? keys : numbers).filter((v) => v !== x);
  const kept = old?.y.filter((v) => options.includes(v)) || [];
  const y =
    k === "table"
      ? options
      : (kept.length ? kept : options).slice(0, single(k) ? 1 : 3);
  return { kind: k, x, y };
}
const colors = ["#129989", "#f0a04d", "#678dd9", "#a684c9", "#dc7081"];
export function Thumb({
  kind: k,
  className = "h-[72px]! w-full!",
}: {
  kind: Kind;
  className?: string;
}) {
  const vs = [26, 43, 32, 55, 48, 62];
  return (
    <svg viewBox="0 0 128 76" className={className} aria-hidden>
      {k === "line" &&
        [0, 1].map((j) => (
          <polyline
            key={j}
            points={vs
              .map((v, i) => 9 + i * 22 + "," + (70 - v * (j ? 0.58 : 1)))
              .join(" ")}
            stroke={colors[j]}
            fill="none"
            strokeLinejoin="round"
            strokeWidth="3"
          />
        ))}
      {k === "area" &&
        [0, 1].map((j) => {
          const pts = vs.map((v, i) => [9 + i * 22, 70 - v * (j ? 0.58 : 1)]);
          const d =
            pts.map((p, i) => `${i ? "L" : "M"}${p[0]},${p[1]}`).join(" ") +
            ` L${pts.at(-1)![0]},70 L${pts[0][0]},70 Z`;
          return (
            <g key={j}>
              <path d={d} fill={colors[j]} opacity={j ? 0.28 : 0.22} />
              <polyline
                points={pts.map((p) => p.join(",")).join(" ")}
                stroke={colors[j]}
                fill="none"
                strokeLinejoin="round"
                strokeWidth="2.5"
              />
            </g>
          );
        })}
      {k === "stack" &&
        vs.map((v, i) => {
          const h1 = v * 0.55;
          const h2 = v * 0.42;
          return (
            <g key={i}>
              <rect
                x={10.5 + i * 19}
                y={70 - h1}
                width="12"
                height={h1}
                fill={colors[0]}
                rx="1.5"
              />
              <rect
                x={10.5 + i * 19}
                y={70 - h1 - h2 - 1}
                width="12"
                height={h2}
                fill={colors[1]}
                rx="1.5"
              />
            </g>
          );
        })}
      {k === "scatter" && (
        <>
          <line
            x1="14"
            y1="66"
            x2="114"
            y2="66"
            stroke="currentColor"
            opacity="0.2"
            strokeWidth="1.5"
          />
          <line
            x1="14"
            y1="10"
            x2="14"
            y2="66"
            stroke="currentColor"
            opacity="0.2"
            strokeWidth="1.5"
          />
          {[
            [26, 54, 0],
            [39, 42, 0],
            [50, 48, 1],
            [62, 31, 0],
            [74, 38, 1],
            [86, 22, 0],
            [96, 27, 1],
            [106, 15, 0],
          ].map(([cx, cy, ci], idx) => (
            <circle
              key={idx}
              cx={cx}
              cy={cy}
              r="4.5"
              fill={colors[ci]}
              opacity="0.88"
            />
          ))}
        </>
      )}
      {k === "bar" &&
        vs.map((v, i) => (
          <g key={i}>
            <rect
              x={6 + i * 20}
              y={70 - v}
              width="8"
              height={v}
              fill={colors[0]}
              rx="1.5"
            />
            <rect
              x={15 + i * 20}
              y={70 - v * 0.65}
              width="8"
              height={v * 0.65}
              rx="1.5"
              fill={colors[1]}
            />
          </g>
        ))}
      {k === "combo" && (
        <>
          {vs.map((v, i) => (
            <rect
              key={i}
              x={11 + i * 19}
              y={70 - v * 0.85}
              width="11"
              height={v * 0.85}
              fill={colors[0]}
              rx="1.5"
              opacity="0.85"
            />
          ))}
          <polyline
            points={vs
              .map(
                (v, i) =>
                  16.5 + i * 19 + "," + (64 - v * 0.72 + (i % 2 ? 12 : -4)),
              )
              .join(" ")}
            stroke={colors[1]}
            fill="none"
            strokeWidth="2.8"
            strokeLinejoin="round"
          />
          {vs.map((v, i) => (
            <circle
              key={`c-${i}`}
              cx={16.5 + i * 19}
              cy={64 - v * 0.72 + (i % 2 ? 12 : -4)}
              r="3"
              fill={colors[1]}
            />
          ))}
        </>
      )}
      {k === "row" &&
        [108, 93, 74, 58, 40].map((v, i) => (
          <rect
            key={v}
            x="10"
            y={9 + i * 13}
            width={v}
            height="8"
            rx="2"
            fill={colors[0]}
            opacity={1 - i * 0.11}
          />
        ))}
      {k === "funnel" &&
        [106, 84, 62, 42, 26].map((w, i) => (
          <rect
            key={w}
            x={(128 - w) / 2}
            y={8 + i * 12}
            width={w}
            height="10"
            rx="2"
            fill={colors[i % colors.length]}
            opacity={0.92}
          />
        ))}
      {(k === "ring" || k === "pie") &&
        [42, 28, 19, 11].map((v, i) => (
          <circle
            key={v}
            cx="64"
            cy="38"
            r={k === "ring" ? 24 : 16}
            fill="none"
            pathLength="100"
            stroke={colors[i]}
            strokeDasharray={v + " 100"}
            strokeDashoffset={-[0, 42, 70, 89][i]}
            strokeWidth={k === "ring" ? 14 : 32}
            transform="rotate(-90 64 38)"
          />
        ))}
      {k === "number" && (
        <>
          <text
            x="64"
            y="36"
            textAnchor="middle"
            fontSize="26"
            fontWeight="600"
            fill="currentColor"
          >
            1,286
          </text>
          <polyline
            points="15,63 36,51 57,58 86,46 112,41"
            stroke={colors[0]}
            fill="none"
            strokeWidth="3"
          />
        </>
      )}
      {k === "gauge" && (
        <>
          <path
            d="M 32 58 A 32 32 0 0 1 96 58"
            fill="none"
            stroke="currentColor"
            opacity="0.14"
            strokeWidth="10"
            strokeLinecap="round"
          />
          <path
            d="M 32 58 A 32 32 0 0 1 96 58"
            fill="none"
            pathLength="100"
            stroke={colors[0]}
            strokeWidth="10"
            strokeLinecap="round"
            strokeDasharray="78 100"
          />
          <text
            x="64"
            y="57"
            textAnchor="middle"
            fontSize="18"
            fontWeight="600"
            fill="currentColor"
          >
            78%
          </text>
        </>
      )}
      {k === "table" &&
        Array.from({ length: 15 }, (_, i) => (
          <rect
            key={i}
            x={7 + (i % 3) * 39}
            y={7 + Math.floor(i / 3) * 13}
            width="35"
            height="10"
            rx="2"
            fill={i < 3 ? colors[0] : "currentColor"}
            opacity={i < 3 ? 1 : 0.13}
          />
        ))}
    </svg>
  );
}
export function Gallery({
  rows,
  name,
  current,
  close,
  choose,
  dirty,
}: {
  rows: Row[];
  name: string;
  current?: Kind;
  close: () => void;
  choose: (k: Kind) => void | Promise<void>;
  dirty?: boolean;
}) {
  const initialTab =
    groups.find((g) => g.items.some((item) => item.kind === current))?.title ??
    groups[0].title;
  const [tab, setTab] = useState(initialTab);
  const [selected, set] = useState(current);
  const [busy, setBusy] = useState(false);

  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o && !busy) close();
      }}
    >
      <DialogContent className="sm:max-w-[760px] p-6 max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>选择图表类型</DialogTitle>
          <DialogDescription>
            {name} · {rows.length} 行 · {Object.keys(rows[0] || {}).length} 列
            {dirty ? " · 下一步将同时保存当前工具草稿" : ""}
          </DialogDescription>
        </DialogHeader>
        <Tabs value={tab} onValueChange={setTab} className="space-y-4">
          <TabsList className="w-full justify-start overflow-x-auto">
            {groups.map((g) => {
              const hasSelected = g.items.some((i) => i.kind === selected);
              return (
                <TabsTrigger key={g.title} value={g.title} className="gap-1.5">
                  {g.title}
                  {hasSelected && (
                    <span className="h-1.5 w-1.5 rounded-full bg-teal-600 dark:bg-teal-400" />
                  )}
                </TabsTrigger>
              );
            })}
          </TabsList>
          {groups.map((g) => (
            <TabsContent key={g.title} value={g.title} className="mt-0">
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                {g.items.map(({ kind: k, hint }) => {
                  const mapped = mapping(k, rows);
                  const disabled =
                    k === "combo"
                      ? mapped.y.length < 2
                      : k === "scatter"
                        ? !mapped.x || !mapped.y.length
                        : !mapped.y.length && k !== "table";
                  return (
                    <Button
                      variant="outline"
                      size="fit"
                      type="button"
                      key={k}
                      disabled={disabled}
                      aria-pressed={selected === k}
                      onClick={() => set(k)}
                      className="relative grid justify-items-center border rounded-xl py-3 px-2 gap-1 hover:bg-muted/40 disabled:opacity-45 aria-pressed:ring-1 aria-pressed:ring-teal-600 aria-pressed:border-teal-600 aria-pressed:bg-teal-500/5 dark:aria-pressed:border-teal-400 dark:aria-pressed:ring-teal-400"
                    >
                      {selected === k && (
                        <Check className="absolute right-2 top-2 size-4 text-teal-600 dark:text-teal-400" />
                      )}
                      <Thumb kind={k} />
                      <span className="font-medium text-[13px]">{types[k]}</span>
                      <span className="text-center text-xs leading-snug text-muted-foreground">
                        {disabled
                          ? k === "combo"
                            ? "至少需要两个数值指标"
                            : k === "scatter"
                              ? "至少需要两个数值列"
                              : "缺少所需数值或维度"
                          : hint}
                      </span>
                    </Button>
                  );
                })}
              </div>
            </TabsContent>
          ))}
        </Tabs>
        <DialogFooter className="sm:items-center sm:justify-between">
          <div className="text-xs text-muted-foreground">
            {selected ? `已选：${types[selected]}` : "请选择一种图表类型"}
          </div>
          <div className="flex gap-2 justify-end">
            <Button variant="outline" onClick={close} disabled={busy}>
              取消
            </Button>
            <Button
              disabled={!selected || busy}
              onClick={async () => {
                if (!selected) return;
                setBusy(true);
                try {
                  await choose(selected);
                } finally {
                  setBusy(false);
                }
              }}
            >
              {current
                ? "切换图表"
                : dirty
                  ? "保存工具并配置字段"
                  : "下一步 · 配置字段"}
              <ArrowRight />
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
