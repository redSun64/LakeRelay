import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Dialog,
  DialogHeader,
  DialogContent,
  DialogTitle,
  DialogDescription,
} from "@/components/ui/dialog";
import { load, type User } from "./Account";

export function PasswordDialog({
  target,
  close,
}: {
  target?: User;
  close: () => void;
}) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [done, setDone] = useState(false);
  const title = target ? "重置密码" : "修改密码";
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) close();
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>
            {target
              ? "为「" + target.Name + "」设置新密码，该用户需要重新登录。"
              : "修改后所有设备都需要重新登录。"}
          </DialogDescription>
        </DialogHeader>
        {done ? (
          <>
            <p className="text-sm">
              密码已重置，请通过安全渠道将新密码告知用户。
            </p>
            <Button onClick={close}>完成</Button>
          </>
        ) : (
          <form
            className="grid gap-4 text-sm"
            onSubmit={async (e) => {
              e.preventDefault();
              const data = new FormData(e.currentTarget);
              if (data.get("password") !== data.get("repeat")) {
                setError("两次输入的新密码不一致");
                return;
              }
              setBusy(true);
              setError("");
              try {
                await load("/api/users/password", "POST", {
                  ID: target?.ID,
                  currentPassword: data.get("currentPassword") || "",
                  password: data.get("password"),
                });
                if (target) setDone(true);
                else location.replace("/");
              } catch (err) {
                setError((err as Error).message);
              } finally {
                setBusy(false);
              }
            }}
          >
            {!target && (
              <label>
                当前密码
                <Input
                  required
                  className="mt-2"
                  name="currentPassword"
                  type="password"
                  autoComplete="current-password"
                />
              </label>
            )}
            <label>
              新密码
              <Input
                required
                className="mt-2"
                name="password"
                type="password"
                minLength={8}
                autoComplete="new-password"
                placeholder="至少 8 个字符，最多 72 字节"
              />
            </label>
            <label>
              确认新密码
              <Input
                required
                className="mt-2"
                name="repeat"
                type="password"
                autoComplete="new-password"
              />
            </label>
            {error && (
              <p role="alert" className="text-destructive">
                {error}
              </p>
            )}
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                onClick={close}
              >
                取消
              </Button>
              <Button disabled={busy}>{busy ? "保存中…" : title}</Button>
            </div>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
