import { PaperPlaneTiltIcon } from "@phosphor-icons/react";
import { Placeholder } from "../../shell/placeholder.tsx";
import type { Section } from "../registry.ts";
import { tr } from "../../shared/i18n.ts";

const Submit = () => <Placeholder title="Submit" about="Checking and packing a design arrive with the flows package." />;

export default { id: "submit", aliases: [], get title() { return tr("Submit"); }, icon: PaperPlaneTiltIcon, order: -1, Component: Submit } satisfies Section;
