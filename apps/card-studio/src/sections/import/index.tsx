import { DownloadSimpleIcon } from "@phosphor-icons/react";
import { Placeholder } from "../../shell/placeholder.tsx";
import type { Section } from "../registry.ts";

const Import = () => <Placeholder title="Import" about="Designs, pictures and friends' cards arrive with the flows package." />;

export default { id: "import", aliases: [], title: "Import", icon: DownloadSimpleIcon, order: 3, Component: Import } satisfies Section;
