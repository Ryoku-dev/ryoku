// "code" blocks show skeleton(); a table's cols are shares of its width
export type Block =
  | { kind: "p" | "li" | "note"; text: string }
  | { kind: "table"; cols: number[]; head: string[]; rows: string[][] }
  | { kind: "code" };

export function sections(tr: (text: string) => string): { title: string; blocks: Block[] }[];
export function skeleton(): string;
