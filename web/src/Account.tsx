import { createContext, useEffect, useState, type ReactNode } from "react";
import {
  AlertCircle,
  ArrowRight,
  Check,
  Copy,
  LoaderCircle,
  LogIn,
  RefreshCw,
  ShieldCheck,
} from "lucide-react";
import { PasswordDialog } from "./PasswordDialog";
import logo from "./studio-icon.svg";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { LanguageSwitcher } from "@/components/language-switcher";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";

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
  const [copied, setCopied] = useState(false);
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
    <main className="relative grid min-h-screen place-items-center bg-muted/30 px-4 py-10">
      <div className="absolute top-4 right-4">
        <LanguageSwitcher />
      </div>
      <div className="w-full max-w-[400px]">
        <div className="mb-6 flex flex-col items-center gap-3 text-center">
          <img className="size-12" src={logo} alt="" />
          <div>
            <h1 className="text-[22px] leading-[30px] font-semibold tracking-[-0.02em]">
              LakeRelay
            </h1>
            <p className="mt-1 text-[13px] leading-5 text-muted-foreground">
              Data &amp; MCP
            </p>
          </div>
        </div>

        <Card className="shadow-sm">
          {!state ? (
            <>
              <CardHeader>
                <CardTitle>正在确认登录状态</CardTitle>
                <CardDescription>正在连接当前服务，请稍候…</CardDescription>
              </CardHeader>
              <CardContent className="flex items-center gap-2 text-sm text-muted-foreground">
                <LoaderCircle className="size-4 animate-spin" />
                正在加载…
              </CardContent>
            </>
          ) : state.error ? (
            <>
              <CardHeader>
                <CardTitle>无法连接服务</CardTitle>
                <CardDescription>
                  请确认服务已启动，然后重新尝试连接。
                </CardDescription>
              </CardHeader>
              <CardContent>
                <Button
                  className="w-full"
                  size="lg"
                  onClick={() => location.reload()}
                >
                  <RefreshCw />
                  重新连接
                </Button>
              </CardContent>
            </>
          ) : state.empty ? (
            <>
              <CardHeader>
                <CardTitle>暂未加入工作空间</CardTitle>
                <CardDescription>
                  当前账号尚未分配到任何工作空间。请复制用户 ID 发给工作空间管理员。
                </CardDescription>
              </CardHeader>
              <CardContent className="grid gap-4">
                <div className="grid gap-2">
                  <Label>用户 ID</Label>
                  <div className="flex items-center gap-2 rounded-lg border bg-muted/40 p-2">
                    <code className="min-w-0 flex-1 break-all font-mono text-[12px] leading-[18px] text-foreground">
                      {state.user?.ID}
                    </code>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={async () => {
                        await navigator.clipboard.writeText(state.user!.ID);
                        setCopied(true);
                        window.setTimeout(() => setCopied(false), 1600);
                      }}
                    >
                      {copied ? <Check /> : <Copy />}
                      {copied ? "已复制" : "复制"}
                    </Button>
                  </div>
                </div>
                {state.user?.Local && state.password && (
                  <Button variant="outline" onClick={() => change(true)}>
                    修改密码
                  </Button>
                )}
                {changing && <PasswordDialog close={() => change(false)} />}
              </CardContent>
              <CardFooter className="justify-end">
                <Exit />
              </CardFooter>
            </>
          ) : (
            <>
              <CardHeader>
                <CardTitle className="text-lg">登录工作台</CardTitle>
                <CardDescription>
                  {state.demo
                    ? "演示环境 · 可选择管理员、开发者或待加入用户体验不同权限。"
                    : "使用本地账号登录，访问数据工作台与 MCP 服务。"}
                </CardDescription>
              </CardHeader>
              <CardContent className="grid gap-4">
                {state.password && (
                  <form
                    className="grid gap-4"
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
                    <div className="grid gap-2">
                      <Label htmlFor="login-username">用户名</Label>
                      <Input
                        id="login-username"
                        className="h-10"
                        name="username"
                        autoComplete="username"
                        autoFocus
                        required
                        placeholder="请输入用户名"
                      />
                    </div>
                    <div className="grid gap-2">
                      <Label htmlFor="login-password">密码</Label>
                      <Input
                        id="login-password"
                        className="h-10"
                        type="password"
                        name="password"
                        autoComplete="current-password"
                        required
                        placeholder="请输入密码"
                      />
                    </div>
                    {error && (
                      <Alert variant="destructive">
                        <AlertCircle />
                        <AlertDescription>{error}</AlertDescription>
                      </Alert>
                    )}
                    <Button
                      type="submit"
                      size="lg"
                      className="w-full"
                      disabled={busy}
                    >
                      {busy ? (
                        <LoaderCircle className="animate-spin" />
                      ) : (
                        <LogIn />
                      )}
                      {busy ? "登录中…" : "登录"}
                    </Button>
                  </form>
                )}
                {state.oidc && (
                  <>
                    {state.password && (
                      <div className="flex items-center gap-3">
                        <Separator className="flex-1" />
                        <span className="text-xs text-muted-foreground">或</span>
                        <Separator className="flex-1" />
                      </div>
                    )}
                    <Button
                      variant={state.password ? "outline" : "default"}
                      size="lg"
                      className="w-full"
                      asChild
                    >
                      <a href="/auth/login">
                        {state.demo ? "选择演示身份" : "企业统一登录"}
                        <ArrowRight />
                      </a>
                    </Button>
                  </>
                )}
              </CardContent>
              <CardFooter className="justify-between gap-2 text-xs text-muted-foreground">
                <span className="flex items-center gap-1.5">
                  <ShieldCheck className="size-3.5" />
                  {state.password ? "本地账号登录" : "统一身份认证"}
                </span>
                {state.password && !state.oidc && (
                  <span>凭据仅保存在当前实例</span>
                )}
              </CardFooter>
            </>
          )}
        </Card>
      </div>
    </main>
  );
}
