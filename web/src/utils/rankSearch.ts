import { levenshteinDistance } from './levenshtein';

// Match tiers, best first. Names and aliases are treated equally so that an
// alias prefix (e.g. Captain Falcon's "falcon") cannot outrank an exact or
// closer name match (e.g. "Falco").
const EXACT = 0;
const PREFIX = 1;
const SUBSTRING = 2;
const NONE = 3;

function tierFor(term: string, q: string): number {
  if (term === q) return EXACT;
  if (term.startsWith(q)) return PREFIX;
  if (term.includes(q)) return SUBSTRING;
  return NONE;
}

/**
 * Rank items against a search query. Items keep all entries (non-matches are
 * sorted last by edit distance). An item's optional `aliases` string array is
 * considered alongside its label.
 */
export function rankSearch<T>(query: string, items: T[], getLabel: (item: T) => string): T[] {
  const q = query.trim().toLowerCase();
  if (!q) return items;

  return items
    .map((item, index) => {
      const aliases: string[] = (item as { aliases?: string[] }).aliases ?? [];
      const terms = [getLabel(item), ...aliases].map(t => t.toLowerCase());
      const tier = Math.min(...terms.map(t => tierFor(t, q)));
      const distance = Math.min(...terms.map(t => levenshteinDistance(q, t)));
      return { item, index, tier, distance };
    })
    .sort((a, b) => a.tier - b.tier || a.distance - b.distance || a.index - b.index)
    .map(({ item }) => item);
}
