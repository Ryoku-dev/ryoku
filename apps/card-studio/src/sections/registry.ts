// Every section: src/sections/<name>/index.tsx default-exports a Section, found here by folder
// so packages never edit a shared list. Names and aliases are the deep-link names of
// ryoku/shell/ipc/control.go studioSection; an unknown name opens Design, as there.
import type { Icon } from "@phosphor-icons/react";
import type { ComponentType } from "react";

export interface Section {
  id: string;
  aliases: string[]; // other deep-link names that open this section
  title: string; // get title() { return tr("Create"); }: the extractor finds it and the rail follows the language
  icon: Icon;
  order: number; // place on the rail; below 0 keeps it off the rail (reached by link)
  Component: ComponentType;
}

const modules = import.meta.glob<{ default: Section }>("./*/index.tsx", { eager: true });
export const sections = Object.values(modules).map(module => module.default).sort((a, b) => a.order - b.order);

export const sectionFor = (name: string): Section =>
  sections.find(section => section.id === name || section.aliases.includes(name)) ?? sections.find(section => section.id === "design")!;
