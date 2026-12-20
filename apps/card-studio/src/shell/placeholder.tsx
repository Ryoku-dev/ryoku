// A section that its package has not built yet.
import type { ReactNode } from "react";

export function Placeholder({ title, about, children }: { title: string; about: string; children?: ReactNode }) {
  return <div className="placeholder">
    <h1>{title}</h1>
    <p>{about}</p>
    {children}
  </div>;
}
