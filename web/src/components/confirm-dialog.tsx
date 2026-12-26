import { useEffect, useState } from "react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";

export interface ConfirmOptions {
  title?: string;
  description: string;
  confirmLabel?: string;
  cancelLabel?: string;
  destructive?: boolean;
}

type PendingConfirm = ConfirmOptions & {
  resolve: (accepted: boolean) => void;
};

let activeListener: ((item: PendingConfirm | null) => void) | null = null;
const pendingQueue: PendingConfirm[] = [];

function pump() {
  if (!activeListener) return;
  activeListener(pendingQueue[0] ?? null);
}

export function askConfirm(input: string | ConfirmOptions): Promise<boolean> {
  const opts: ConfirmOptions = typeof input === "string" ? { description: input } : input;
  return new Promise<boolean>((resolve) => {
    pendingQueue.push({
      title: opts.title ?? "请确认操作",
      description: opts.description,
      confirmLabel: opts.confirmLabel ?? "确认",
      cancelLabel: opts.cancelLabel ?? "取消",
      destructive: opts.destructive,
      resolve,
    });
    if (pendingQueue.length === 1) pump();
  });
}

export function ConfirmHost() {
  const [current, setCurrent] = useState<PendingConfirm | null>(() => pendingQueue[0] ?? null);

  useEffect(() => {
    activeListener = setCurrent;
    pump();
    return () => {
      if (activeListener === setCurrent) activeListener = null;
    };
  }, []);

  const settle = (accepted: boolean) => {
    const item = pendingQueue.shift();
    item?.resolve(accepted);
    pump();
  };

  return (
    <AlertDialog
      open={Boolean(current)}
      onOpenChange={(open) => {
        if (!open && current) settle(false);
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{current?.title ?? "请确认操作"}</AlertDialogTitle>
          <AlertDialogDescription className="whitespace-pre-line">
            {current?.description ?? ""}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel onClick={() => settle(false)}>
            {current?.cancelLabel ?? "取消"}
          </AlertDialogCancel>
          <AlertDialogAction
            variant={current?.destructive ? "destructive" : "default"}
            onClick={() => settle(true)}
          >
            {current?.confirmLabel ?? "确认"}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
