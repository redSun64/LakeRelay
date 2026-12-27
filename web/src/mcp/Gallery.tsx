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
import {
  types,
  fields,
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
  if (k === "number") x = "";
  const options = (k === "table" ? keys : numbers).filter((v) => v !== x);
  const kept = old?.y.filter((v) => options.includes(v)) || [];
  const y =
    k === "table"
      ? options
      : (kept.length ? kept : options).slice(0, single(k) ? 1 : 3);
  return { kind: k, x, y };
}
const colors = ["#129989", "#f0a04d", "#678dd9", "#a684c9", "#dc7081"];
function Thumb({ kind: k }: { kind: Kind }) {
  const vs = [26, 43, 32, 55, 48, 62];
  return (
    <svg viewBox="0 0 128 76" className="h-[75px]! w-full!" aria-hidden>
      {k === "line" &&
        [0, 1].map((j) => (
          <polyline
            key={j}
            points={vs
              .map((v, i) => 8 + i * 22 + "," + (70 - v * (j ? 0.58 : 1)))
              .join(" ")}
            stroke={colors[j]}
            fill="none"
            strokeLinejoin="round"
            strokeWidth="3"
          />
        ))}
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
  const [selected, set] = useState(current),
    [busy, setBusy] = useState(false);
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o && !busy) close();
      }}
    >
      <DialogContent className="sm:max-w-[730px] p-6 max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>选择图表类型</DialogTitle>
          <DialogDescription>
            {name} · {rows.length} 行 · {Object.keys(rows[0] || {}).length} 列
            {dirty ? " · 下一步将同时保存当前工具草稿" : ""}
          </DialogDescription>
        </DialogHeader>
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
          {(Object.keys(types) as Kind[]).map((k, i) => {
            const disabled = !mapping(k, rows).y.length && k !== "table";
            return (
              <Button
                variant="outline"
                size="fit"
                type="button"
                key={k}
                disabled={disabled}
                aria-pressed={selected === k}
                onClick={() => set(k)}
                className="relative grid justify-items-center  border rounded-xl py-3 px-2 gap-1 hover:bg-muted/40 disabled:opacity-45 aria-pressed:ring-1 aria-pressed:ring-teal-600 aria-pressed:border-teal-600 aria-pressed:bg-teal-500/5"
              >
                {selected === k && (
                  <Check className="absolute right-2 top-2 size-4 text-teal-600" />
                )}
                <Thumb kind={k} />
                <span className="font-medium text-[13px]">{types[k]}</span>
                <span className="text-xs text-muted-foreground">
                  {disabled
                    ? "缺少所需数值或维度"
                    : [
                        "时间趋势",
                        "分组比较",
                        "分类排名",
                        "构成占比",
                        "占比对比",
                        "单个数值",
                        "明细数据",
                      ][i]}
                </span>
              </Button>
            );
          })}
        </div>
        <DialogFooter>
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
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
