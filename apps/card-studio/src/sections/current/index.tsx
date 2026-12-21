import { IdentificationCardIcon } from "@phosphor-icons/react";
import { Placeholder } from "../../shell/placeholder.tsx";
import type { Section } from "../registry.ts";
import { tr } from "../../shared/i18n.ts";

const Current = () => <Placeholder title="Your card" about="What this machine wears arrives with the flows package." />;

// the classic places open the Hub's classic window through the shell; a link that reaches here lands on Your card
export default {
  id: "current", aliases: ["picture", "adjust", "words", "layout", "badge"], get title() { return tr("Your card"); },
  icon: IdentificationCardIcon, order: 1, Component: Current,
} satisfies Section;
