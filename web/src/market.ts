import { checkedPrices, providerLines, type CheckedPrice } from './catalog-data.ts';

export interface Provider {
  id: string;
  name: string;
  country: string;
  site: string;
  services: string[];
  places: string[];
  pros: string[];
  cons: string[];
  en: string;
  es: string;
  own?: boolean; // added by the administrator
}
export interface MarketData {
  sources: Record<string, { url: string; fetchedAt: string | null; error?: string }>;
  plans: {
    provider: string;
    name: string;
    cpu: number;
    memory: number;
    disk: number;
    traffic: number;
    amount: number;
    currency: string;
    places: number;
  }[];
  domains: Record<string, { registration: number; renewal: number; transfer: number }>;
  rates: Record<string, number>;
  tlds: string[];
}
export interface Offer {
  provider: string;
  plan: string;
  cpu: number;
  memory: number;
  disk: number;
  traffic: number;
  amount: number;
  renewal: number;
  term: number;
  currency: string;
  live: boolean;
  note?: CheckedPrice['note'];
  source: string;
  at: string;
}

export const providers: Provider[] = providerLines
  .trim()
  .split('\n')
  .map((line) => {
    const [id, name, country, site, services, places, pros, cons, en, es] = line.split('|');
    const list = (s: string) => s.split(' ').filter(Boolean);
    return {
      id,
      name,
      country,
      site,
      services: list(services),
      places: list(places),
      pros: list(pros),
      cons: list(cons),
      en,
      es,
    };
  });

export function offers(data: MarketData | null): Offer[] {
  const live = (data?.plans || []).map((p) => ({
    provider: p.provider,
    plan: p.name,
    cpu: p.cpu,
    memory: p.memory,
    disk: p.disk,
    traffic: p.traffic,
    amount: p.amount,
    renewal: p.amount,
    term: 0,
    currency: p.currency,
    live: true,
    source: data!.sources[p.provider]?.url || '',
    at: data!.sources[p.provider]?.fetchedAt || '',
  }));
  const checked = checkedPrices.map((p) => ({
    provider: p.provider,
    plan: p.plan,
    cpu: p.cpu,
    memory: p.memory,
    disk: p.disk,
    traffic: 0,
    amount: p.amount,
    renewal: p.renewal ?? p.amount,
    term: p.term || 0,
    currency: p.currency,
    live: false,
    note: p.note,
    source: p.source,
    at: p.at,
  }));
  return [...live, ...checked];
}

// Without a rate the answer is null: a wrong conversion is worse than none.
export function convert(
  amount: number,
  from: string,
  to: string,
  rates: Record<string, number>,
): number | null {
  if (from === to) return amount;
  const a = from === 'USD' ? 1 : rates[from];
  const b = to === 'USD' ? 1 : rates[to];
  return a && b ? (amount / a) * b : null;
}

export interface Item {
  id: string;
  label: string;
  amount: number; // first price
  renewal: number; // price afterwards
  every: 'month' | 'year';
  term: number; // months at the first price
  currency: string;
  setup: number; // once
  quantity: number;
}
export interface Scenario {
  id: string;
  name: string;
  items: Item[];
}
export interface Assumptions {
  years: number;
  currency: string;
  growth: number; // % a year on renewal prices
  tax: number; // % on everything
}

// Cost of each year. The first price is kept during its term; growth applies to
// the prices that follow, once for each full year since the start.
export function yearly(item: Item, a: Assumptions, rates: Record<string, number>): number[] | null {
  const out: number[] = [];
  for (let year = 0; year < a.years; year++) {
    let sum = year === 0 ? item.setup : 0;
    const later = item.renewal * (1 + a.growth / 100) ** year;
    if (item.every === 'year') sum += year * 12 < item.term ? item.amount : later;
    else
      for (let m = year * 12; m < year * 12 + 12; m++) sum += m < item.term ? item.amount : later;
    const converted = convert(
      sum * item.quantity * (1 + a.tax / 100),
      item.currency,
      a.currency,
      rates,
    );
    if (converted === null) return null;
    out.push(converted);
  }
  return out;
}

export function scenarioCost(s: Scenario, a: Assumptions, rates: Record<string, number>) {
  const years = Array.from({ length: a.years }, () => 0);
  const missing: string[] = [];
  for (const item of s.items) {
    const cost = yearly(item, a, rates);
    if (!cost) missing.push(item.currency);
    else cost.forEach((c, i) => (years[i] += c));
  }
  return { years, total: years.reduce((x, y) => x + y, 0), missing: [...new Set(missing)] };
}

const special: Record<string, string> = { uk: 'GB', ac: 'AC', su: 'SU', eu: 'EU', tp: 'TL' };
export const countryOf = (tld: string) => {
  const last = tld.split('.').pop()!;
  return /^[a-z]{2}$/.test(last) ? special[last] || last.toUpperCase() : '';
};

export function countryName(code: string, lang: string): string {
  if (code === 'SU')
    return lang === 'es'
      ? 'Unión Soviética (histórico)'
      : lang === 'ja'
        ? 'ソビエト連邦 (旧)'
        : 'Soviet Union (historic)';
  try {
    return new Intl.DisplayNames([lang], { type: 'region' }).of(code) || code;
  } catch {
    return code;
  }
}

// "Mi Tienda ñ.com" becomes the ASCII label that registries use.
export function domainLabel(text: string): string {
  const first = text
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//, '')
    .replace(/^www\./, '')
    .split(/[./]/)[0]
    .replace(/\s+/g, '-');
  if (!first) return '';
  try {
    return new URL('http://' + first + '.com').hostname.replace(/\.com$/, '');
  } catch {
    return '';
  }
}

// "2026-07-23" is that day everywhere, not midnight in London.
export const showDay = (v: string, locale: string) =>
  new Date(v.length === 10 ? v + 'T12:00:00' : v).toLocaleDateString(locale, {
    dateStyle: 'medium',
  });
