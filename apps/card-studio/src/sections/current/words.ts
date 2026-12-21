// The words the card prints, checked as profile.go checks them (design.md R33), so a field says
// which one Go would refuse before the write is sent: no markup and no control or format character
// (profilePlainText), name 128, tagline 512, Stand's name 64, and at most 16 big words of 128 each.
import { tr } from "../../shared/i18n.ts";

export const LIMITS = { name: 128, tagline: 512, standName: 64, epithets: 16 };

// Go's rule, in words the card can print: Qt would read markup as rich text, and a control
// character can hide a path or a key
const MARKUP = /[\p{Cc}\p{Cf}<>&\uFFFD]/u;

/** Why Go would refuse this text, or "" when it would take it. */
export function refusal(text: string, limit: number): string {
  if (MARKUP.test(text)) return tr("Names and mottos cannot hold markup or control characters.");
  if ([...text].length > limit) return tr("That is over the %1 characters this line holds.", limit);
  return "";
}

/** The big words, as CardEditor.qml splits the comma list: trimmed, and blanks left out. */
export const splitWords = (list: string) => list.split(",").map(word => word.trim()).filter(word => word.length > 0);

/** Why a list of big words would not be kept. */
export const listRefusal = (words: string[]) =>
  words.length > LIMITS.epithets ? tr("At most %1 big words fit on the card.", LIMITS.epithets)
    : words.map(word => refusal(word, LIMITS.name)).find(why => why) ?? "";

/** A field left as it was writes nothing (CardEditor.qml: `if (text === stored) return`). */
export const unchanged = (value: string, stored: string, list = false) =>
  list ? splitWords(value).join(",") === splitWords(stored).join(",") : value === stored;
