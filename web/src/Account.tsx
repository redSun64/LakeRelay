import { createContext, useEffect, useState, type ReactNode } from "react";
import { Button } from "@/components/ui/button";

export type User = {
  roles: Record<string, string>;
  ID: string;
  Name: string;
  Email: string;
  Platform: number;
  Disabled: number;
  Role: string;
};
export let accountID = "";
export const Current = createContext<User | null>(null);
export async function load(path: string, method = "GET", body?: unknown) {
  const res = await fetch(path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw Error("请求失败，请检查账号和权限");
  return res.json();
}
function Exit() {
  return (
    <form action="/auth/logout" method="post">
      <Button variant="outline">退出登录</Button>
    </form>
  );
}
export function Gate({ children }: { children: ReactNode }) {
  const [state, set] = useState<{
    enabled: boolean;
    demo?: boolean;
    user?: User;
    empty?: boolean;
    error?: boolean;
  }>();
  useEffect(() => {
    let active = true;
    async function check() {
      const res = await fetch("/auth/me");
      if (res.ok && !res.headers.get("content-type")?.includes("json"))
        return { enabled: false };
      if (!res.ok) throw Error();
      const data = await res.json();
      if (data.enabled && data.user.ID) {
        accountID = data.user.ID;
        data.user.roles = data.roles || {};
        sessionStorage.removeItem("ads:admin-token");
        localStorage.removeItem("ads:admin-token");
        data.empty = !(await load("/api/workspaces")).workspaces.length;
      }
      return data;
    }
    check()
      .then((d) => {
        if (active) set(d);
      })
      .catch(() => {
        if (active) set({ enabled: true, error: true });
      });
    return () => {
      active = false;
    };
  }, []);
  if (state && !state.enabled) return children;
  if (state?.user?.ID && !state.empty)
    return <Current.Provider value={state.user}>{children}</Current.Provider>;
  return (
    <main className="grid min-h-screen place-items-center bg-muted/40">
      <section className="grid w-full max-w-sm gap-5 rounded-xl border bg-background p-8 shadow-sm">
        <h1 className="text-xl font-semibold">Agent Data Studio</h1>
        {state?.demo && (
          <p className="text-sm text-muted-foreground">
            演示环境 · 可选择管理员、开发者或待加入用户体验不同权限。
          </p>
        )}
        {!state ? (
          "正在确认登录状态…"
        ) : state.error ? (
          <Button onClick={() => location.reload()}>连接失败，重试</Button>
        ) : state.empty ? (
          <>
            <p>暂未加入工作空间。请将以下用户 ID 发给工作空间管理员。</p>
            <code className="break-all text-sm">{state.user?.ID}</code>
            <Button
              onClick={() => navigator.clipboard.writeText(state.user!.ID)}
            >
              复制用户 ID
            </Button>
            <Exit />
          </>
        ) : (
          <Button asChild>
            <a href="/auth/login">登录工作台</a>
          </Button>
        )}
      </section>
    </main>
  );
}
