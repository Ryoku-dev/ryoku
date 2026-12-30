// One question at a time, asked with buttons: ask() resolves with the index of the button
// pressed, or -1 when the person dismissed it. dialogs.tsx draws it.
interface Question { title: string; body?: string; actions: string[]; answer(choice: number): void }
export let current: Question | null = null;
const waiting: Question[] = [];
const listeners = new Set<() => void>();
const changed = () => { for (const listener of listeners) listener(); };

export function ask(question: { title: string; body?: string; actions: string[] }): Promise<number> {
  return new Promise(resolve => {
    waiting.push({ ...question, answer: resolve });
    if (!current) {
      current = waiting.shift()!;
      changed();
    }
  });
}

export function answer(choice: number) {
  current?.answer(choice);
  current = waiting.shift() ?? null;
  changed();
}

export function listen(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}
