import { DownloadSimpleIcon } from "@phosphor-icons/react";
import { Placeholder } from "../../shell/placeholder.tsx";
import type { Section } from "../registry.ts";
import { tr } from "../../shared/i18n.ts";

const Import = () => <Placeholder title="Import" about="Designs, pictures and friends' cards arrive with the flows package." />;

export default { id: "import", aliases: [], get title() { return tr("Import"); }, icon: DownloadSimpleIcon, order: 3, Component: Import } satisfies Section;
