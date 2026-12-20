// Three-way merge of two edits of one project from a common base. Plain objects merge field by
// field and lists of {id} (layers, effects) by id, so two people who changed different things
// both keep them. Other lists and values are taken whole. Where both sides changed the same
// thing, local wins and the path lands in `conflicts` so the person hears about it.

export interface Merged<T> { value: T; conflicts: string[] }

type Item = { id: string };
const same = (a: unknown, b: unknown) => a === b || JSON.stringify(a) === JSON.stringify(b);
const plain = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const keyed = (value: unknown): value is Item[] => Array.isArray(value) && value.every(item => plain(item) && typeof item.id === "string");

export function merge<T>(base: T, local: T, remote: T): Merged<T> {
  const conflicts: string[] = [];
  return { value: walk(base, local, remote, "", conflicts) as T, conflicts };
}

function walk(base: unknown, local: unknown, remote: unknown, path: string, conflicts: string[]): unknown {
  if (same(local, remote) || same(base, remote)) return local;
  if (same(base, local)) return remote;
  if (plain(base) && plain(local) && plain(remote)) {
    const out: Record<string, unknown> = {};
    for (const key of new Set([...Object.keys(local), ...Object.keys(remote), ...Object.keys(base)])) {
      const value = walk(base[key], local[key], remote[key], path ? `${path}.${key}` : key, conflicts);
      if (value !== undefined) out[key] = value;
    }
    return out;
  }
  if (keyed(base) && keyed(local) && keyed(remote)) return list(base, local, remote, path, conflicts);
  conflicts.push(path);
  return local;
}

function list(base: Item[], local: Item[], remote: Item[], path: string, conflicts: string[]): Item[] {
  const b = new Map(base.map(item => [item.id, item]));
  const l = new Map(local.map(item => [item.id, item]));
  const r = new Map(remote.map(item => [item.id, item]));
  const kept = new Map<string, Item>();
  for (const id of new Set([...l.keys(), ...r.keys()])) {
    const at = `${path}.${id}`;
    if (l.has(id) && r.has(id)) kept.set(id, walk(b.get(id), l.get(id), r.get(id), at, conflicts) as Item);
    else if (l.has(id)) {
      // remote removed it: gone, unless it is new here or was edited here meanwhile
      if (!b.has(id)) kept.set(id, l.get(id)!);
      else if (!same(b.get(id), l.get(id))) { conflicts.push(at); kept.set(id, l.get(id)!); }
    } else if (!b.has(id)) kept.set(id, r.get(id)!);
    else if (!same(b.get(id), r.get(id))) conflicts.push(at); // removed here, edited there: stays removed
  }
  // The order of the side that moved things wins (local when both did); what only the other
  // side has goes in after the item it followed there.
  const common = (items: Item[]) => items.map(item => item.id).filter(id => b.has(id) && l.has(id) && r.has(id));
  const localMoved = !same(common(local), common(base));
  const [first, second] = localMoved ? [local, remote] : [remote, local];
  const order = first.map(item => item.id).filter(id => kept.has(id));
  second.forEach((item, at) => {
    if (!kept.has(item.id) || order.includes(item.id)) return;
    const before = second.slice(0, at).reverse().find(other => order.includes(other.id));
    order.splice(before ? order.indexOf(before.id) + 1 : 0, 0, item.id);
  });
  return order.map(id => kept.get(id)!);
}
