import { BooksIcon } from "@phosphor-icons/react";
import { Placeholder } from "../../shell/placeholder.tsx";
import type { Section } from "../registry.ts";
import { tr } from "../../shared/i18n.ts";

const Resources = () => <Placeholder title="Resources" about="Where to find art for a card arrives with the editor package." />;

export default { id: "resources", aliases: [], get title() { return tr("Resources"); }, icon: BooksIcon, order: -1, Component: Resources } satisfies Section;
