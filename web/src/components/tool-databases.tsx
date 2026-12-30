import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import type { Connection, ToolDef, Workspace } from "@/types/studio";
import { Select, SelectTrigger, SelectValue, SelectContent, SelectItem } from "@/components/ui/select";

export function ToolDatabases({ workspace, source, tool, change }: {
  workspace: Workspace; source: Connection; tool: ToolDef; change: (t: ToolDef) => void;
}) {
  const [refs, setRefs] = useState<string[]>([]);
  const [error, setError] = useState("");
  const params = JSON.stringify(tool.params);
  useEffect(() => {
    let active = true;
    const timer = setTimeout(() => {
      api.databaseReferences(workspace.id, { connectionId: source.id, content: tool.content, params: JSON.parse(params) })
        .then(r => { if (active) { setRefs(r.databases); setError(""); } })
        .catch(e => { if (active) { setRefs([]); setError(e.message); } });
    }, 450);
    return () => { active = false; clearTimeout(timer); };
  }, [workspace.id, source.id, tool.content, params]);
  const grants = tool.databaseGrants ?? {};
  const names = [...new Set([...refs,...Object.keys(grants)])];
  return <div className="space-y-2 rounded-md border bg-muted/20 p-3 text-xs">
    <div>默认执行库 · <span className="font-mono">{source.database}</span>
      <span className="ml-3 text-muted-foreground">{error || (refs.length ? "SQL 引用了以下外部库，请逐库授权" : "当前 SQL 未引用其他库")}</span>
    </div>
    {names.map(db=>{
      const peers = workspace.connections.filter(c=>c.purpose==="direct" && c.dialect==="mysql" &&
        c.database===db && c.endpointLabel===source.endpointLabel && c.profileId===source.profileId &&
        !!c.tenantPolicy?.enabled===!!source.tenantPolicy?.enabled);
      return <div key={db} className="flex items-center gap-3">
        <span className="font-mono">{db}</span>
        {!refs.includes(db) && <span className="text-muted-foreground">未引用，建议撤销</span>}
        {!peers.length && <span className="text-destructive">请接入同一连接并核对隔离模式</span>}
        <Select value={grants[db] || "none"} onValueChange={id=>{
          const next: Record<string,string> = Object.assign(Object.create(null), grants); if(id==="none") delete next[db]; else next[db]=id;
          change({...tool,databaseGrants:next});
        }}>
          <SelectTrigger aria-label={"授权 "+db} className="ml-auto max-w-72"><SelectValue placeholder="授权已失效"/></SelectTrigger>
          <SelectContent>
            <SelectItem value="none">不授权</SelectItem>
            {peers.map(c=><SelectItem key={c.id} value={c.id}>允许 · {c.name}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>;
    })}
  </div>;
}
