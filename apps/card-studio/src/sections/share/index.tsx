import { ShareNetworkIcon } from "@phosphor-icons/react";
import { Placeholder } from "../../shell/placeholder.tsx";
import type { Section } from "../registry.ts";
import { tr } from "../../shared/i18n.ts";

const Share = () => <Placeholder title="Share" about="Pictures, moving cards and links arrive with the flows package." />;

export default { id: "share", aliases: [], get title() { return tr("Share"); }, icon: ShareNetworkIcon, order: 4, Component: Share } satisfies Section;
