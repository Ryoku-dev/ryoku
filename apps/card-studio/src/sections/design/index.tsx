import { PaintBrushIcon } from "@phosphor-icons/react";
import { useEffect } from "react";
import { takePending } from "../../editor/pending.ts";
import { Workspace } from "../../editor/workspace.tsx";
import { tr } from "../../shared/i18n.ts";
import { planeFor, takeFiles } from "../../editor/actions.ts";
import { toast } from "../../shell/toasts.tsx";
import { pending } from "../current/banner.tsx";
import { navigate } from "../../shell/router.ts";
import { Placeholder } from "../../shell/placeholder.tsx";
import { store, useStore } from "../../store/index.ts";
import { Button } from "../../ui/button";
import type { Section } from "../registry.ts";

function Design() {
  const open = useStore(s => !!s.project);
  // "Add picture to design" in Your card leaves its picture here (G18): one undoable layer, once
  useEffect(() => {
    if (open) void takePending(pending, async file => { await takeFiles([file], { plane: planeFor(store.project!) }); })
      .catch(error => toast((error as Error).message, { error: true }));
  }, [open]);
  if (!open) return <Placeholder title={tr("Design\u0004card")} about={tr("Open a design in Create first.")}>
    <div><Button onClick={() => navigate("create")}>{tr("Create")}</Button></div>
  </Placeholder>;
  return <Workspace />;
}

export default { id: "design", aliases: ["assistant"], get title() { return tr("Design\u0004card"); }, icon: PaintBrushIcon, order: 1, Component: Design } satisfies Section;
