import { localeOf, type Language } from './i18n.ts';
// The usual schedules, without having to know how cron writes them.
export type Every = 'minutes' | 'hours' | 'day' | 'week' | 'month' | 'custom';
export interface When {
  every: Every;
  step: number; // minutes or hours
  time: string; // HH:MM
  weekday: number; // 0 is Sunday
  day: number; // of the month
  custom: string;
}

export const firstWhen: When = {
  every: 'day',
  step: 15,
  time: '03:00',
  weekday: 1,
  day: 1,
  custom: '0 3 * * *',
};

export function toCron(w: When): string {
  const [h, m] = w.time.split(':').map(Number);
  switch (w.every) {
    case 'minutes':
      return `*/${w.step} * * * *`;
    case 'hours':
      return w.step === 1 ? `${m} * * * *` : `${m} */${w.step} * * *`;
    case 'day':
      return `${m} ${h} * * *`;
    case 'week':
      return `${m} ${h} * * ${w.weekday}`;
    case 'month':
      return `${m} ${h} ${w.day} * *`;
    default:
      return w.custom.trim();
  }
}

// fromCron recognizes what toCron writes. Anything else stays as it is.
export function fromCron(text: string): When {
  const w: When = { ...firstWhen, custom: text, every: 'custom' };
  const pad = (n: string) => n.padStart(2, '0');
  let m = /^\*\/(\d+) \* \* \* \*$/.exec(text);
  if (m && [5, 10, 15, 20, 30].includes(Number(m[1])))
    return { ...w, every: 'minutes', step: Number(m[1]) };
  m = /^(\d+) (?:\*|\*\/(\d+)) \* \* \*$/.exec(text);
  if (m && [1, 2, 3, 4, 6, 8, 12].includes(Number(m[2] || 1)))
    return { ...w, every: 'hours', step: Number(m[2] || 1), time: '00:' + pad(m[1]) };
  m = /^(\d+) (\d+) (\*|\d+) \* (\*|[0-7])$/.exec(text);
  if (!m || (m[3] !== '*' && m[4] !== '*')) return w;
  const time = pad(m[2]) + ':' + pad(m[1]);
  if (m[3] !== '*')
    return Number(m[3]) <= 28 ? { ...w, every: 'month', time, day: Number(m[3]) } : w;
  return m[4] !== '*'
    ? { ...w, every: 'week', time, weekday: Number(m[4]) % 7 }
    : { ...w, every: 'day', time };
}

// clock tells a moment in the zone of the server and, when it is another one,
// also in the one of whoever is looking.
export function clock(at: Date, zone: string, lang: Language, mine?: string): string {
  const show = (timeZone?: string) =>
    at.toLocaleString(localeOf(lang), {
      dateStyle: 'medium',
      timeStyle: 'short',
      timeZone,
    });
  let there: string;
  try {
    there = show(zone);
  } catch {
    return show(mine); // a zone this browser does not know
  }
  const here = show(mine);
  return here === there
    ? there
    : `${there} (${here} ${lang === 'es' ? 'para ti' : lang === 'ja' ? 'あなたの時刻' : 'for you'})`;
}

export function describe(text: string, lang: Language): string {
  const w = fromCron(text);
  const es = lang === 'es';
  const day = new Intl.DateTimeFormat(lang, { weekday: 'long', timeZone: 'UTC' }).format(
    new Date(Date.UTC(2023, 0, 1 + w.weekday)), // the 1st was a Sunday
  );
  const minute = Number(w.time.slice(3));
  if (lang === 'ja')
    switch (w.every) {
      case 'minutes':
        return `${w.step} 分ごと`;
      case 'hours':
        return (w.step === 1 ? '毎時' : `${w.step} 時間ごと`) + (minute ? ` (${minute} 分)` : '');
      case 'day':
        return `毎日 ${w.time}`;
      case 'week':
        return `毎週${day} ${w.time}`;
      case 'month':
        return `毎月 ${w.day} 日 ${w.time}`;
      default:
        return text;
    }
  switch (w.every) {
    case 'minutes':
      return es ? `Cada ${w.step} minutos` : `Every ${w.step} minutes`;
    case 'hours': {
      const at = minute ? (es ? `, al minuto ${minute}` : `, at minute ${minute}`) : '';
      if (w.step === 1) return (es ? 'Cada hora' : 'Every hour') + at;
      return (es ? `Cada ${w.step} horas` : `Every ${w.step} hours`) + at;
    }
    case 'day':
      return es ? `Todos los días a las ${w.time}` : `Every day at ${w.time}`;
    case 'week':
      return es ? `Cada ${day} a las ${w.time}` : `Every ${day} at ${w.time}`;
    case 'month':
      return es
        ? `El día ${w.day} de cada mes a las ${w.time}`
        : `Day ${w.day} of each month at ${w.time}`;
    default:
      return text;
  }
}
