import { tr } from "../shared/i18n.ts";
// A close waits for the job it interrupted. In particular inspect may still produce a private
// preview after close was requested; cancel only that revision, not a newer writer's preview.
export function mediaJob(cancel: (revision: string) => Promise<unknown>, detach: () => void) {
  let pending: Promise<unknown> | null = null;
  let ending: Promise<void> | null = null;
  let preview: string | null = null;
  return {
    get closing() { return !!ending; },
    get busy() { return !!pending; },
    run<T>(task: () => Promise<T>): Promise<T> {
      if (ending || pending) return Promise.reject(new Error(tr("Media picker is busy.")));
      const work = Promise.resolve().then(task).finally(() => { pending = null; });
      pending = work;
      return work;
    },
    preview(revision: string | null) { preview = revision; },
    finish() {
      ending ??= (async () => {
        await pending?.catch(() => undefined);
        try { if (preview) await cancel(preview); } finally { detach(); }
      })();
      return ending;
    },
  };
}

export const clock = (ms: number) => {
  const t = Math.round(ms / 100);
  return `${Math.floor(t / 600)}:${String(Math.floor(t / 10) % 60).padStart(2, "0")}.${t % 10}`;
};

export const cut = (total: number, start: number, span: number) => {
  const length = Math.round(Math.max(5000, Math.min(total, 60000, span)));
  return { start: Math.round(Math.max(0, Math.min(total - length, start))), span: length };
};
