import type { Asset } from './types.ts';

export const daysLeft = (date: string, now = new Date()): number | null => {
  const at = Date.parse(date.slice(0, 10) + 'T00:00:00Z');
  if (Number.isNaN(at)) return null;
  return Math.round((at - Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())) / 86_400_000);
};

// What is spent per month in each currency. They are never added together: the
// exchange rate would make the total look more exact than it is.
export function monthly(list: Pick<Asset, 'cost' | 'currency' | 'months'>[]): [string, number][] {
  const sums = new Map<string, number>();
  for (const a of list)
    if (a.cost > 0 && a.months > 0)
      sums.set(a.currency, (sums.get(a.currency) || 0) + a.cost / a.months);
  return [...sums].sort((a, b) => a[0].localeCompare(b[0]));
}
