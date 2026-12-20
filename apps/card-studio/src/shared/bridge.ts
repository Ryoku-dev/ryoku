// The window's side of IPC. Main answers every channel with an envelope (electron/ipc/context.mts);
// call() unwraps it into the value or a StudioError that keeps the kind and the hub's answer.

declare global {
  interface Window {
    studio: {
      invoke(channel: string, payload?: unknown): Promise<unknown>;
      on(channel: string, receive: (payload: unknown) => void): () => void;
    };
  }
}

type Reply = { ok: true; value: unknown } | { ok: false; error: { kind: string; message: string; data?: unknown } };

// kind: "input", "error", "conflict", "refusal", "timeout", "missing", "canceled" or "output"
export class StudioError extends Error {
  kind: string;
  data?: unknown;
  constructor(message: string, kind: string, data?: unknown) {
    super(message);
    this.kind = kind;
    this.data = data;
  }
}

export async function call<T>(channel: string, payload?: unknown): Promise<T> {
  const reply = await window.studio.invoke(channel, payload) as Reply;
  if (reply.ok) return reply.value as T;
  throw new StudioError(reply.error.message, reply.error.kind, reply.error.data);
}

export const listen = <T>(channel: string, receive: (payload: T) => void): (() => void) =>
  window.studio.on(channel, receive as (payload: unknown) => void);
