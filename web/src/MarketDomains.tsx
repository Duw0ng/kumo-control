import { useMemo, useState } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import { checkedDomains } from './catalog-data';
import {
  convert,
  countryName,
  countryOf,
  domainLabel,
  showDay,
  type Item,
  type MarketData,
} from './market';
import { copy, type Language } from './i18n';

interface Row {
  tld: string;
  registration: number;
  renewal: number;
  currency: string;
  seller: string;
  source: string;
  at: string;
}
const usual = ['com', 'net', 'org', 'io', 'dev', 'app', 'com.ar', 'ar'];

export function MarketDomains({
  data,
  currency,
  onCurrency,
  country,
  onCountry,
  countries,
  canAdd,
  onAdd,
  money,
  lang,
}: {
  data: MarketData;
  currency: string;
  onCurrency: (c: string) => void;
  country: string;
  onCountry: (c: string) => void;
  countries: { code: string; name: string }[];
  canAdd: boolean;
  onAdd: (item: Omit<Item, 'id'>) => void;
  money: (n: number, code: string) => string;
  lang: Language;
}) {
  const t = copy[lang];
  const [name, setName] = useState('');
  const [chosen, setChosen] = useState(usual);
  const [found, setFound] = useState<{ domain: string; state: string; expires?: string }[] | null>(
    null,
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [text, setText] = useState('');
  const [kind, setKind] = useState<'all' | 'country' | 'generic'>('all');
  const [years, setYears] = useState(5);
  const [more, setMore] = useState(100);

  const rows = useMemo(() => {
    const at = data.sources.porkbun?.fetchedAt || '';
    const priced: Row[] = Object.entries(data.domains).map(([tld, d]) => ({
      tld,
      registration: d.registration,
      renewal: d.renewal,
      currency: 'USD',
      seller: 'Porkbun',
      source: 'https://porkbun.com/tld/' + tld,
      at,
    }));
    const official: Row[] = checkedDomains.map((d) => ({ ...d, seller: 'NIC Argentina' }));
    const known = new Set([...priced, ...official].map((r) => r.tld));
    return [
      ...official,
      ...priced,
      ...data.tlds
        .filter((x) => !known.has(x))
        .map((tld) => ({
          tld,
          registration: 0,
          renewal: 0,
          currency: '',
          seller: '',
          source: 'https://www.iana.org/domains/root/db/' + tld + '.html',
          at: '',
        })),
    ];
  }, [data]);
  const total = (r: Row) =>
    r.currency
      ? convert(r.registration + r.renewal * (years - 1), r.currency, currency, data.rates)
      : null;
  const shown = rows
    .filter((r) => {
      const c = countryOf(r.tld);
      return (
        (kind === 'all' || (kind === 'country') === !!c) &&
        (!country || c === country) &&
        ('.' + r.tld + ' ' + (c && countryName(c, lang)))
          .toLowerCase()
          .includes(text.trim().toLowerCase())
      );
    })
    .sort(
      (a, b) => (total(a) ?? Infinity) - (total(b) ?? Infinity) || a.tld.localeCompare(b.tld) || 0,
    );
  const label = domainLabel(name);
  const toggle = (tld: string) =>
    setChosen(chosen.includes(tld) ? chosen.filter((x) => x !== tld) : [...chosen, tld].slice(-12));
  const search = async () => {
    setBusy(true);
    setError('');
    setFound(null);
    try {
      setFound(await api.lookupDomains(label, chosen));
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const show = (n: number, r: Row) => {
    const c = convert(n, r.currency, currency, data.rates);
    return c === null ? money(n, r.currency) : money(c, currency);
  };
  return (
    <>
      <section className="panel import-panel">
        <h2>{t.dmSearch}</h2>
        <p className="muted tiny">{t.dmSearchHelp}</p>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void search();
          }}
        >
          <div className="filters">
            <input
              aria-label={t.dmName}
              placeholder={t.dmName}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <button className="primary" disabled={!label || !chosen.length || busy}>
              {busy ? t.loading : t.dmLook}
            </button>
          </div>
          <div className="filters">
            {chosen.map((x) => (
              <button
                type="button"
                key={x}
                className="small active"
                aria-label={t.disRemove + ' .' + x}
                onClick={() => toggle(x)}
              >
                .{x} ×
              </button>
            ))}
          </div>
        </form>
        {error && (
          <div className="alert" role="alert">
            {error}
          </div>
        )}
        {found && (
          <ul className="compose-changes" aria-live="polite">
            {found.map((f) => (
              <li key={f.domain}>
                <strong>{f.domain}</strong>
                <span
                  className={
                    'pill ' + (f.state === 'free' ? 'ok' : f.state === 'taken' ? 'bad' : 'neutral')
                  }
                >
                  {f.state === 'free' ? t.dmFree : f.state === 'taken' ? t.dmTaken : t.dmUnknown}
                  {f.expires && ' · ' + t.dmExpires + ' ' + f.expires}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>
      <section className="panel">
        <div className="panel-head">
          <p className="muted tiny">
            {rows.length} {t.dmHelp}
          </p>
          <div className="filters">
            <input
              type="search"
              aria-label={t.sysFilter}
              placeholder={t.sysFilter}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
            <select
              aria-label={t.mkKind}
              value={kind}
              onChange={(e) => setKind(e.target.value as typeof kind)}
            >
              <option value="all">{t.dmAll}</option>
              <option value="country">{t.dmCountry}</option>
              <option value="generic">{t.dmGeneric}</option>
            </select>
            <select
              aria-label={t.mkCountry}
              value={country}
              onChange={(e) => onCountry(e.target.value)}
            >
              <option value="">{t.mkAnyCountry}</option>
              {countries.map((c) => (
                <option key={c.code} value={c.code}>
                  {c.name}
                </option>
              ))}
            </select>
            <select
              aria-label={t.plYears}
              value={years}
              onChange={(e) => setYears(Number(e.target.value))}
            >
              {[1, 3, 5, 10].map((n) => (
                <option key={n} value={n}>
                  {n} {t.mkYears}
                </option>
              ))}
            </select>
            <select
              aria-label={t.mkCurrency}
              value={currency}
              onChange={(e) => onCurrency(e.target.value)}
            >
              {[...new Set(['USD', 'EUR', 'ARS', ...Object.keys(data.rates).sort()])].map((c) => (
                <option key={c}>{c}</option>
              ))}
            </select>
          </div>
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>{t.mkDomain}</th>
                <th>{t.dmFirst}</th>
                <th>{t.dmRenewal}</th>
                <th>
                  {t.dmTotal} {years} {t.mkYears}
                </th>
                <th>{t.mkOrigin}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {shown.slice(0, more).map((r) => {
                const c = countryOf(r.tld);
                const sum = total(r);
                return (
                  <tr key={r.seller + r.tld}>
                    <td>
                      <b>.{r.tld}</b>
                      {c && <small className="muted block">{countryName(c, lang)}</small>}
                    </td>
                    <td>{r.currency ? show(r.registration, r) : '—'}</td>
                    <td>
                      {r.currency ? show(r.renewal, r) : '—'}
                      {r.renewal > r.registration * 1.5 && (
                        <small className="block market-warn">{t.dmRises}</small>
                      )}
                    </td>
                    <td>{sum === null ? '—' : <b>{money(sum, currency)}</b>}</td>
                    <td>
                      <a href={r.source} target="_blank" rel="noopener noreferrer">
                        {r.seller || t.mkRegistry} ↗
                      </a>
                      {r.at && (
                        <small className="muted block">
                          {showDay(r.at, lang === 'es' ? 'es-419' : 'en')}
                        </small>
                      )}
                    </td>
                    <td>
                      <div className="action-row">
                        <button className="secondary small" onClick={() => toggle(r.tld)}>
                          {chosen.includes(r.tld) ? '✓ ' : ''}
                          {t.dmLook}
                        </button>
                        {r.currency && (
                          <button
                            className="secondary small"
                            disabled={!canAdd}
                            onClick={() =>
                              onAdd({
                                label: '.' + r.tld + ' (' + r.seller + ')',
                                amount: r.registration,
                                renewal: r.renewal,
                                every: 'year',
                                term: 12,
                                currency: r.currency,
                                setup: 0,
                                quantity: 1,
                              })
                            }
                          >
                            {t.mkAdd}
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          {shown.length > more && (
            <button className="secondary" onClick={() => setMore(more + 200)}>
              {t.portMore} ({shown.length - more})
            </button>
          )}
        </div>
      </section>
    </>
  );
}
