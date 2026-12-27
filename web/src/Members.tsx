import { useContext, useEffect, useState } from "react";
import {
  Check,
  ChevronsUpDown,
  Copy,
  LogOut,
  MoreHorizontal,
  Plus,
  Search,
  UserPlus,
  Users,
  ShieldCheck,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@/components/ui/select";
import { SidebarMenuButton } from "@/components/ui/sidebar";
import { Current, load, type User } from "./Account";

type Space = { id: string; name: string; slug: string };
const title = (u: User) => u.Name || u.Email || u.ID;
const label = (r: string) => (r === "admin" ? "管理员" : "开发者");
const style =
  "flex w-full items-center gap-2 rounded-md px-2 py-2 text-left text-sm hover:bg-accent focus-visible:bg-accent";
function Icon({ name, round = false }: { name: string; round?: boolean }) {
  const shades = [
    "bg-indigo-500/15 text-indigo-600",
    "bg-teal-500/15 text-teal-600",
    "bg-amber-500/15 text-amber-600",
    "bg-sky-500/15 text-sky-600",
  ];
  return (
    <span
      className={
        "grid size-8 shrink-0 place-items-center text-sm font-semibold " +
        (round ? "rounded-full " : "rounded-lg ") +
        shades[(name.charCodeAt(0) || 0) % 4]
      }
    >
      {name.slice(0, 1).toUpperCase()}
    </span>
  );
}
export function useAccess(space: string) {
  const me = useContext(Current);
  const role = me?.roles[space];
  return { me, role, manage: role === "admin" || !!me?.Platform };
}
export function Switcher({
  space,
  spaces,
  change,
}: {
  space: Space;
  spaces: Space[];
  change: (id: string) => void;
}) {
  const { me, role } = useAccess(space.id);
  const [open, toggle] = useState(false),
    [create, show] = useState(false),
    [query, search] = useState(""),
    [busy, setBusy] = useState(false);
  const filtered = spaces.filter((s) =>
    (s.name + " " + s.slug).toLowerCase().includes(query.trim().toLowerCase()),
  );
  return (
    <>
      <Popover
        open={open}
        onOpenChange={(o) => {
          toggle(o);
          search("");
        }}
      >
        <PopoverTrigger asChild>
          <button
            aria-label="切换工作空间"
            className="mt-3 flex w-full items-center gap-2 rounded-lg border bg-background p-2 text-left shadow-xs hover:bg-accent group-data-[collapsible=icon]:mt-1 group-data-[collapsible=icon]:border-0 group-data-[collapsible=icon]:p-0"
          >
            <Icon name={space.name} />
            <span className="min-w-0 flex-1 group-data-[collapsible=icon]:hidden">
              <strong className="block truncate text-sm font-medium">
                {space.name}
              </strong>
              <span className="block truncate text-xs text-muted-foreground">
                {role ? label(role) + " · " : ""}
                {space.slug}
              </span>
            </span>
            <ChevronsUpDown className="size-4 text-muted-foreground group-data-[collapsible=icon]:hidden" />
          </button>
        </PopoverTrigger>
        <PopoverContent className="w-72 p-1.5">
          <div className="flex items-center gap-2 border-b px-2">
            <Search className="size-4 text-muted-foreground" />
            <input
              aria-label="搜索工作空间"
              className="h-10 w-full text-sm outline-none"
              placeholder="搜索工作空间"
              value={query}
              onChange={(e) => search(e.target.value)}
            />
          </div>
          <p className="px-2 pb-1 pt-3 text-xs text-muted-foreground">
            我的工作空间 · {spaces.length}
          </p>
          <div className="max-h-64 overflow-auto">
            {filtered.map((s) => (
              <button
                key={s.id}
                className={style}
                onClick={() => {
                  toggle(false);
                  if (space.id !== s.id) change(s.id);
                }}
              >
                <Icon name={s.name} />
                <span className="min-w-0 flex-1 truncate">
                  {s.name}
                  <small className="block text-muted-foreground">
                    {me?.roles[s.id] ? label(me.roles[s.id]) : s.slug}
                  </small>
                </span>
                {s.id === space.id && <Check className="size-4" />}
              </button>
            ))}
            {!filtered.length && (
              <p className="p-4 text-sm text-muted-foreground">
                没有匹配的空间
              </p>
            )}
          </div>
          {!!me?.Platform && (
            <div className="mt-1 border-t pt-1">
              <button
                className={style}
                onClick={() => {
                  toggle(false);
                  show(true);
                }}
              >
                <Plus className="size-4" />
                创建工作空间
              </button>
            </div>
          )}
        </PopoverContent>
      </Popover>
      <Dialog open={create} onOpenChange={show}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>创建工作空间</DialogTitle>
            <DialogDescription>
              创建后你将成为空间管理员，成员和数据源独立管理。
            </DialogDescription>
          </DialogHeader>
          <form
            className="grid gap-4 text-sm"
            onSubmit={async (e) => {
              e.preventDefault();
              setBusy(true);
              try {
                const ws = await load(
                  "/api/workspaces",
                  "POST",
                  Object.fromEntries(new FormData(e.currentTarget)),
                );
                location.assign(
                  "/?ws=" + encodeURIComponent(ws.id) + "&page=members",
                );
              } catch {
                toast.error("创建失败，请检查空间标识是否已存在");
                setBusy(false);
              }
            }}
          >
            <label>
              空间名称
              <Input
                className="mt-2"
                required
                name="name"
                placeholder="例如，园区安全生产"
              />
            </label>
            <label>
              空间标识
              <Input
                className="mt-2"
                required
                name="slug"
                pattern="[a-z0-9_\-]+"
                placeholder="park-safety"
              />
              <span className="text-xs text-muted-foreground">
                使用小写字母、数字、短横线或下划线
              </span>
            </label>
            <Button disabled={busy}>创建并进入</Button>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
export function Profile({ space }: { space: string }) {
  const { me, role } = useAccess(space);
  useEffect(() => {
    if (me) localStorage.setItem("ads:last:" + me.ID, space);
  }, [me, space]);
  if (!me) return null;
  return (
    <Popover>
      <PopoverTrigger asChild>
        <SidebarMenuButton className="h-12 border-t" tooltip={title(me)}>
          <Icon name={title(me)} round />
          <span className="flex-1 truncate">
            {title(me)}
            <small className="block text-muted-foreground">
              {me.Platform ? "平台管理员" : label(role || "")}
            </small>
          </span>
          <ChevronsUpDown />
        </SidebarMenuButton>
      </PopoverTrigger>
      <PopoverContent side="top">
        <p className="truncate px-2 py-2 text-xs text-muted-foreground">
          {me.Email || me.ID}
        </p>
        <button
          className={style}
          onClick={() =>
            navigator.clipboard
              .writeText(me.ID)
              .then(() => toast.success("用户 ID 已复制"))
          }
        >
          <Copy className="size-4" />
          复制用户 ID
        </button>
        <form action="/auth/logout" method="post">
          <button className={style}>
            <LogOut className="size-4" />
            退出登录
          </button>
        </form>
      </PopoverContent>
    </Popover>
  );
}
function Choice({
  value,
  options,
  change,
}: {
  value: string;
  options: string[][];
  change: (s: string) => void;
}) {
  return (
    <Select value={value} onValueChange={change}>
      <SelectTrigger className="h-9 min-w-28">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {options.map(([key, text]) => (
          <SelectItem key={key} value={key}>
            {text}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
const roles = [
  ["developer", "开发者"],
  ["admin", "管理员"],
];
export function Members({ space }: { space: Space }) {
  const { me, role, manage } = useAccess(space.id);
  const [platform, tab] = useState(role !== "admin"),
    [query, search] = useState(""),
    [filter, setFilter] = useState("all");
  const [members, setMembers] = useState<User[]>([]),
    [users, setUsers] = useState<User[]>([]);
  const [creating, create] = useState(false),
    [initialRole, assign] = useState("developer"),
    [creationError, report] = useState("");
  const [adding, add] = useState(false),
    [target, pick] = useState<User | null>(null),
    [id, setID] = useState(""),
    [nextRole, setRole] = useState("developer");
  const [status, setStatus] = useState("loading"),
    [busy, setBusy] = useState(false);
  const path = "/api/workspaces/" + encodeURIComponent(space.id) + "/members";
  async function refresh() {
    try {
      const [a, b] = await Promise.all([
        role === "admin" ? load(path) : [],
        me?.Platform ? load("/api/users") : [],
      ]);
      setMembers(a);
      setUsers(b);
      setStatus("ready");
    } catch {
      setStatus("error");
    }
  }
  useEffect(() => {
    if (manage) void refresh();
  }, [manage, space.id]);
  if (!me || !manage)
    return (
      <p className="p-8 text-muted-foreground">仅管理员可以访问用户管理。</p>
    );
  const rows = platform ? users : members;
  const shown = rows.filter(
    (u) =>
      (u.Name + " " + u.Email + " " + u.ID)
        .toLowerCase()
        .includes(query.trim().toLowerCase()) &&
      (filter === "all" || (platform ? String(u.Disabled) : u.Role) === filter),
  );
  const available = users.filter(
    (u) => !u.Disabled && !members.some((m) => m.ID === u.ID),
  );
  async function save(body: Partial<User>, remove = false) {
    setBusy(true);
    try {
      await load(
        platform ? "/api/users" : path,
        remove ? "DELETE" : "POST",
        body,
      );
      pick(null);
      add(false);
      setID("");
      setRole("developer");
      await refresh();
      toast.success("已更新用户权限");
    } catch {
      toast.error("操作失败，请核对用户 ID 和管理权限");
    } finally {
      setBusy(false);
    }
  }
  const action = platform
    ? target?.Disabled
      ? "启用账号"
      : "禁用账号"
    : "移出工作空间";
  return (
    <section className="mx-auto max-w-6xl space-y-6 py-2">
      <header className="flex items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">用户管理</h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {platform
              ? "管理所有已登录用户的账号状态。"
              : space.name + " · 管理成员访问权限与角色"}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {!platform && (
            <Button variant="outline" onClick={() => add(true)}>
              <UserPlus />
              添加成员
            </Button>
          )}
          {!!me.Platform && me.password && (
            <Button
              onClick={() => {
                create(true);
                report("");
                assign(role === "admin" ? "developer" : "none");
              }}
            >
              <Plus />
              新增用户
            </Button>
          )}
        </div>
      </header>
      <div className="flex gap-6 border-b">
        {[false, true]
          .filter((p) => (p ? me.Platform : role === "admin"))
          .map((p) => (
            <button
              key={String(p)}
              onClick={() => {
                tab(p);
                search("");
                setFilter("all");
              }}
              className={
                "flex items-center gap-2 border-b-2 pb-3 text-sm " +
                (platform === p
                  ? "border-primary font-medium"
                  : "border-transparent text-muted-foreground")
              }
            >
              {p ? (
                <ShieldCheck className="size-4" />
              ) : (
                <Users className="size-4" />
              )}
              {p ? "平台用户" : "空间成员"}
              <span className="rounded bg-muted px-1.5 text-xs">
                {p ? users.length : members.length}
              </span>
            </button>
          ))}
      </div>
      <div className="flex gap-3">
        <div className="relative w-full max-w-sm">
          <Search className="absolute left-3 top-2.5 size-4 text-muted-foreground" />
          <Input
            value={query}
            onChange={(e) => search(e.target.value)}
            className="pl-9"
            placeholder="搜索姓名、邮箱或用户 ID"
          />
        </div>
        <Choice
          value={filter}
          change={setFilter}
          options={
            platform
              ? [
                  ["all", "全部状态"],
                  ["0", "正常"],
                  ["1", "已禁用"],
                ]
              : [["all", "全部角色"], ...roles]
          }
        />
      </div>
      <div className="overflow-auto rounded-xl border bg-card">
        <table className="w-full min-w-[580px] text-left text-sm">
          <thead className="bg-muted/50 text-xs text-muted-foreground">
            <tr>
              {[
                "用户",
                platform ? "平台身份" : "空间角色",
                "账号状态",
                "操作",
              ].map((t) => (
                <th key={t} className="px-5 py-3 font-medium last:text-right">
                  {t}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {shown.map((u) => (
              <tr key={u.ID} className="border-t hover:bg-muted/30">
                <td className="px-5 py-4">
                  <div className="flex items-center gap-3">
                    <Icon name={title(u)} round />
                    <div>
                      <span className="font-medium">{title(u)}</span>
                      {u.ID === me.ID && (
                        <small className="ml-2 rounded bg-muted px-1.5 py-0.5">
                          我
                        </small>
                      )}
                      <p className="mt-0.5 text-xs text-muted-foreground">
                        {u.Email || u.ID}
                      </p>
                    </div>
                  </div>
                </td>
                <td className="px-5">
                  {platform ? (
                    u.Platform ? (
                      "平台管理员"
                    ) : (
                      "普通用户"
                    )
                  ) : u.ID === me.ID ? (
                    label(u.Role)
                  ) : (
                    <Choice
                      value={u.Role}
                      options={roles}
                      change={(Role) => void save({ ID: u.ID, Role })}
                    />
                  )}
                </td>
                <td className="px-5">
                  <span
                    className={
                      "inline-flex items-center gap-1.5 rounded-full px-2 py-1 text-xs " +
                      (u.Disabled
                        ? "bg-muted text-muted-foreground"
                        : "bg-emerald-500/10 text-emerald-700 dark:text-emerald-400")
                    }
                  >
                    <span className="size-1.5 rounded-full bg-current" />
                    {u.Disabled ? "已禁用" : "正常"}
                  </span>
                </td>
                <td className="px-5 text-right">
                  <Popover>
                    <PopoverTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={title(u) + "的操作"}
                      >
                        <MoreHorizontal />
                      </Button>
                    </PopoverTrigger>
                    <PopoverContent align="end" className="w-44">
                      <button
                        className={style}
                        onClick={() =>
                          navigator.clipboard
                            .writeText(u.ID)
                            .then(() => toast.success("用户 ID 已复制"))
                        }
                      >
                        复制用户 ID
                      </button>
                      {u.ID !== me.ID && !(platform && u.Platform) && (
                        <button
                          className={style + " text-destructive"}
                          onClick={() => pick(u)}
                        >
                          {platform
                            ? u.Disabled
                              ? "启用账号"
                              : "禁用账号"
                            : "移出工作空间"}
                        </button>
                      )}
                    </PopoverContent>
                  </Popover>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!shown.length && (
          <div className="border-t p-10 text-center text-sm text-muted-foreground">
            {status === "loading" ? (
              "正在加载…"
            ) : status === "error" ? (
              <Button variant="outline" onClick={refresh}>
                加载失败，重试
              </Button>
            ) : (
              "没有匹配的用户"
            )}
          </div>
        )}
        <footer className="border-t px-5 py-3 text-xs text-muted-foreground">
          共 {shown.length} 位{platform ? "用户" : "成员"}
        </footer>
      </div>
      <Dialog open={creating} onOpenChange={create}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>新增用户</DialogTitle>
            <DialogDescription>
              创建可直接登录的内部账号，无需邮箱验证。
            </DialogDescription>
          </DialogHeader>
          <form
            className="grid gap-4 text-sm"
            onSubmit={async (e) => {
              e.preventDefault();
              setBusy(true);
              report("");
              const data = Object.fromEntries(new FormData(e.currentTarget));
              try {
                await load("/api/users/create", "POST", {
                  ...data,
                  ...(initialRole === "none"
                    ? {}
                    : { workspaceID: space.id, role: initialRole }),
                });
                create(false);
                search("");
                setFilter("all");
                tab(initialRole === "none");
                await refresh();
                toast.success("已创建用户 " + data.username);
              } catch (err) {
                report((err as Error).message);
              } finally {
                setBusy(false);
              }
            }}
          >
            <label>
              用户名
              <Input
                autoComplete="off"
                className="mt-2"
                name="username"
                required
                maxLength={32}
                placeholder="姓名或登录名"
              />
              <span className="text-xs text-muted-foreground">
                支持中文、字母、数字、点、短横线和下划线
              </span>
            </label>
            <label>
              密码
              <Input
                className="mt-2"
                type="password"
                name="password"
                required
                minLength={8}
                autoComplete="new-password"
                placeholder="至少 8 个字符，最多 72 字节"
              />
            </label>
            <div className="grid gap-2">
              <span>加入「{space.name}」</span>
              <Choice
                value={initialRole}
                change={assign}
                options={[
                  ...(role === "admin" ? roles : []),
                  ["none", "暂不加入空间"],
                ]}
              />
            </div>
            {creationError && (
              <p role="alert" className="text-destructive">
                {creationError}
              </p>
            )}
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => create(false)}
              >
                取消
              </Button>
              <Button disabled={busy}>{busy ? "正在创建…" : "确认创建"}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
      <Dialog open={adding} onOpenChange={add}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>添加成员</DialogTitle>
            <DialogDescription>
              将已登录过的用户加入「{space.name}」。
            </DialogDescription>
          </DialogHeader>
          <Input
            placeholder="输入用户 ID 或从下方选择"
            value={id}
            onChange={(e) => setID(e.target.value)}
          />
          {!!available.length && (
            <div className="max-h-48 overflow-auto">
              {available
                .filter((u) =>
                  [u.ID, u.Name, u.Email].some((v) =>
                    v.toLowerCase().includes(id.toLowerCase()),
                  ),
                )
                .map((u) => (
                  <button
                    key={u.ID}
                    className={style}
                    onClick={() => setID(u.ID)}
                  >
                    <Icon name={title(u)} round />
                    {title(u)}{" "}
                    <small className="truncate text-muted-foreground">
                      {u.Email}
                    </small>
                    {id === u.ID && <Check className="ml-auto size-4" />}
                  </button>
                ))}
            </div>
          )}
          <Choice value={nextRole} options={roles} change={setRole} />
          <p className="text-xs text-muted-foreground">
            {nextRole === "admin"
              ? "管理员可管理成员、数据源、发布版本和访问令牌。"
              : "开发者可编写并调试 SQL 工具和工作流。"}
          </p>
          <Button
            disabled={
              busy || !id.trim() || members.some((m) => m.ID === id.trim())
            }
            onClick={() => save({ ID: id.trim(), Role: nextRole })}
          >
            确认添加
          </Button>
        </DialogContent>
      </Dialog>
      <Dialog open={!!target} onOpenChange={() => pick(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{action}</DialogTitle>
            <DialogDescription>
              {target && title(target)} ·{" "}
              {platform
                ? target?.Disabled
                  ? "恢复该用户的登录权限。"
                  : "该用户将无法访问所有工作空间。"
                : "该成员将失去当前空间的访问权限，已有资源保留。"}
            </DialogDescription>
          </DialogHeader>
          <Button
            disabled={busy}
            variant="destructive"
            onClick={() =>
              target &&
              save({ ID: target.ID, Disabled: 1 - target.Disabled }, !platform)
            }
          >
            {action}
          </Button>
        </DialogContent>
      </Dialog>
    </section>
  );
}
