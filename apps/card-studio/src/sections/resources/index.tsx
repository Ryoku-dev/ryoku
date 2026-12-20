import { BooksIcon } from "@phosphor-icons/react";
import { Placeholder } from "../../shell/placeholder.tsx";
import type { Section } from "../registry.ts";

const Resources = () => <Placeholder title="Resources" about="Where to find art for a card arrives with the editor package." />;

export default { id: "resources", aliases: [], title: "Resources", icon: BooksIcon, order: -1, Component: Resources } satisfies Section;
