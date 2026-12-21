// Types for the TypeScript tests that import scripts/sandbox.mjs.
import type { ChildProcess, SpawnOptions } from "node:child_process";

export const SWIFTSHADER: string[];
export const GPU: string[];
export function hubDir(): string;
export function sharedDir(): string;

export interface Box {
  root: string;
  env: Record<string, string>;
  gpu: boolean;
  spawn(command: string, args?: string[], options?: SpawnOptions): ChildProcess;
  run(command: string, args?: string[], options?: SpawnOptions & { input?: string | Buffer }):
    Promise<{ code: number | null; signal: NodeJS.Signals | null; stdout: string; stderr: string }>;
  /** Replace the failing ryoku-ryoni-engine with a quiet one; without it a run that reaches the engine makes close() throw. */
  mockEngine(): void;
  close(): Promise<void>;
}

export function sandbox(options?: { gpu?: boolean }): Promise<Box>;
