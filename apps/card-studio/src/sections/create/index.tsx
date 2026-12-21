import { PlusCircleIcon } from "@phosphor-icons/react";
import { useEffect, useState } from "react";
import * as core from "../../shared/api/core.ts";
import type { ProjectEntry } from "../../shared/project.ts";
import { Placeholder } from "../../shell/placeholder.tsx";
import { navigate } from "../../shell/router.ts";
import { toast } from "../../shell/toasts.tsx";
import { store } from "../../store/index.ts";
import { Button } from "../../ui/button";
import type { Section } from "../registry.ts";
import { tr } from "../../shared/i18n.ts";

const fail = (error: Error) => toast(error.message, { error: true });

// ponytail: the designs list proves the IPC path; templates and pictures arrive with WP7
function Create() {
  const [list, setList] = useState<ProjectEntry[] | null>(null);
  const refresh = () => core.projects().then(setList, error => { setList([]); fail(error); });
  useEffect(() => { void refresh(); }, []);
  const open = (id: string) => store.open(id).then(ok => ok ? navigate("design") : toast("Save the open design first."), fail);
  return <Placeholder title="Create" about="Start a design. Templates and pictures arrive with the flows package.">
    <div className="placeholder-row">
      <Button onClick={() => core.create().then(({ id }) => { void refresh(); return open(id); }, fail)}>New design</Button>
    </div>
    <ul className="design-list" aria-busy={list === null} aria-label="Designs">
      {list?.map(design => <li key={design.id}>
        <button type="button" className="design-row" onClick={() => void open(design.id)}>
          {design.thumb ? <img src={`studio://project/${design.id}/thumb.png`} alt="" /> : <span className="design-thumb" />}
          <span className="design-name">{design.name || "Untitled"}</span>
          <time>{new Date(design.updated * 1000).toLocaleString()}</time>
        </button>
      </li>)}
    </ul>
  </Placeholder>;
}

export default { id: "create", aliases: [], get title() { return tr("Create"); }, icon: PlusCircleIcon, order: 0, Component: Create } satisfies Section;
