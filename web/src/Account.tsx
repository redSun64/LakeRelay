import { createContext, useEffect, useState, type ReactNode } from "react";
import { PasswordDialog } from "./PasswordDialog";
import logo from "./studio-icon.svg";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";

export type User = {
  Local: boolean;
  password?: boolean;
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
  if (!res.ok) {
    const info = await res.json().catch(() => null);
    throw Error(info?.error?.message || "请求失败，请检查账号和权限");
  }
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
  const [changing, change] = useState(false);
  const [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const [state, set] = useState<{
    enabled: boolean;
    demo?: boolean;
    password?: boolean;
    oidc?: boolean;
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
        data.user.password = data.password;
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
        <div className="flex items-center gap-3"><img className="size-10" src={logo} alt="" /><div><h1 className="text-xl font-semibold">LakeRelay</h1><p className="text-xs text-muted-foreground">Agent Data Studio</p></div></div>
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
            {state.user?.Local && state.password && (
              <Button variant="outline" onClick={() => change(true)}>
                修改密码
              </Button>
            )}
            {changing && <PasswordDialog close={() => change(false)} />}
            <Exit />
          </>
        ) : (
          <>
            {state.password && (
              <form
                className="grid gap-4 text-sm"
                onSubmit={async (e) => {
                  e.preventDefault();
                  setBusy(true);
                  setError("");
                  try {
                    await load(
                      "/auth/password",
                      "POST",
                      Object.fromEntries(new FormData(e.currentTarget)),
                    );
                    location.reload();
                  } catch (err) {
                    setError((err as Error).message);
                    setBusy(false);
                  }
                }}
              >
                <label>
                  用户名
                  <Input
                    className="mt-2"
                    name="username"
                    autoComplete="username"
                    required
                    placeholder="请输入用户名"
                  />
                </label>
                <label>
                  密码
                  <Input
                    className="mt-2"
                    type="password"
                    name="password"
                    autoComplete="current-password"
                    required
                    placeholder="请输入密码"
                  />
                </label>
                {error && (
                  <p className="text-destructive" role="alert">
                    {error}
                  </p>
                )}
                <Button disabled={busy}>{busy ? "登录中…" : "登录"}</Button>
              </form>
            )}
            {state.oidc && (
              <Button variant={state.password ? "outline" : "default"} asChild>
                <a href="/auth/login">
                  {state.demo ? "选择演示身份" : "企业统一登录"}
                </a>
              </Button>
            )}
          </>
        )}
      </section>
    </main>
  );
}
