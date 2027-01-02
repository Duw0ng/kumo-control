import { useCallback, useEffect, useMemo, useState } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import { checkedDomains, facts, REVIEWED } from './catalog-data';
import { MarketDomains } from './MarketDomains';
import { MarketPlanner, type Planner } from './MarketPlanner';
import {
  convert,
  countryName,
  countryOf,
  offers,
  providers as catalog,
  showDay,
  type Item,
  type MarketData,
  type Offer,
  type Provider,
} from './market';
import { copy, localeOf, type Language } from './i18n';

type Tab = 'servers' | 'providers' | 'domains' | 'countries' | 'planner';
interface Notes {
  planner?: Planner;
  own?: Provider[];
}
const blank: Planner = {
  assumptions: { years: 3, currency: 'USD', growth: 0, tax: 0 },
  scenarios: [],
};

export default function MarketPage({ demo, lang }: { demo: boolean; lang: Language }) {
  const t = copy[lang];
  const words = t as unknown as Record<string, string>;
  const [tab, setTab] = useState<Tab>('servers');
  const [data, setData] = useState<MarketData | null>(null);
  const [notes, setNotes] = useState<Notes | null>(null);
  const [error, setError] = useState('');
  const [said, setSaid] = useState('');
  const [busy, setBusy] = useState(false);
  const [text, setText] = useState('');
  const [service, setService] = useState('');
  const [country, setCountry] = useState('');
  const [memory, setMemory] = useState(0);
  const [currency, setCurrency] = useState('USD');
  const [compared, setCompared] = useState<string[]>([]);
  const [adding, setAdding] = useState(false);

  const written = lang === 'ja' ? 'en' : lang; // the reviews exist in two languages
  const fail = useCallback((e: unknown) => setError(formatApiError(e, lang)), [lang]);
  useEffect(() => {
    if (demo) return setNotes({ own: [], planner: blank });
    api.market().then(setData).catch(fail);
    api
      .marketNotes()
      .then((n) => setNotes(n as Notes))
      .catch(fail);
  }, [demo, fail]);

  const refresh = async () => {
    setBusy(true);
    setError('');
    try {
      setData(await api.refreshMarket());
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  };
  // Notes are written only after they were read, or an old copy could erase them.
  const save = async (next: Notes) => {
    if (!notes) return;
    const before = notes;
    setNotes(next);
    if (demo) return; // kept only in this page
    try {
      await api.saveMarketNotes(next);
    } catch (e) {
      setNotes(before);
      fail(e);
    }
  };
  const planner = notes?.planner || blank;
  const add = (item: Omit<Item, 'id'>) => {
    const scenarios = planner.scenarios.length
      ? planner.scenarios
      : [{ id: crypto.randomUUID(), name: t.plOption + ' 1', items: [] }];
    const last = scenarios.at(-1)!;
    void save({
      ...notes,
      planner: {
        ...planner,
        scenarios: [
          ...scenarios.slice(0, -1),
          { ...last, items: [...last.items, { ...item, id: crypto.randomUUID() }] },
        ],
      },
    });
    setSaid(item.label + ' → ' + last.name);
  };

  const all = useMemo(() => [...catalog, ...(notes?.own || [])], [notes?.own]);
  const named = useMemo(() => new Map(all.map((p) => [p.id, p])), [all]);
  const list = useMemo(() => offers(data), [data]);
  const rates = data?.rates || {};
  const inCurrency = (o: Offer) => convert(o.amount, o.currency, currency, rates);
  const locale = localeOf(lang, 'en');
  const money = (n: number, code: string) =>
    n.toLocaleString(locale, {
      style: 'currency',
      currency: code,
      maximumFractionDigits: n >= 1000 ? 0 : 2,
    });
  const day = (v: string) => showDay(v, locale);
  const has = (...parts: string[]) =>
    parts.join(' ').toLowerCase().includes(text.trim().toLowerCase());
  const updated = data
    ? Object.values(data.sources)
        .flatMap((s) => s.fetchedAt || [])
        .sort()[0]
    : undefined;
  const failed = data ? Object.entries(data.sources).filter(([, s]) => s.error) : [];

  const countries = useMemo(() => {
    const codes = new Set<string>();
    for (const x of data?.tlds || []) if (countryOf(x)) codes.add(countryOf(x));
    for (const p of all) {
      codes.add(p.country);
      p.places.forEach((c) => /^[A-Z]{2}$/.test(c) && codes.add(c));
    }
    return [...codes]
      .map((code) => ({ code, name: countryName(code, lang) }))
      .sort((a, b) => a.name.localeCompare(b.name, locale));
  }, [data?.tlds, all, lang]);

  const shownOffers = list
    .filter((o) => {
      const p = named.get(o.provider);
      return (
        o.memory >= memory * (o.memory ? 1 : 0) &&
        (!memory || o.memory > 0) &&
        (!country || p?.country === country || !!p?.places.includes(country)) &&
        has(o.plan, p?.name || '')
      );
    })
    .sort((a, b) => (inCurrency(a) ?? Infinity) - (inCurrency(b) ?? Infinity));
  const shownProviders = all.filter(
    (p) =>
      (!service || p.services.includes(service)) &&
      (!country || p.country === country || p.places.includes(country)) &&
      has(p.name, p.site, p[written], countryName(p.country, lang)),
  );
  // Companies from the chosen country go before those that only have servers there.
  if (country)
    shownProviders.sort((a, b) => Number(b.country === country) - Number(a.country === country));
  const cheapest = (id: string) =>
    list
      .filter((o) => o.provider === id)
      .sort((a, b) => (inCurrency(a) ?? Infinity) - (inCurrency(b) ?? Infinity))[0];
  const priceOf = (o?: Offer) => {
    if (!o) return t.mkNoPrice;
    const n = inCurrency(o);
    return (n === null ? money(o.amount, o.currency) : money(n, currency)) + ' / ' + t.mkMonth;
  };
  const link = (href: string, label: string) => (
    <a href={href} target="_blank" rel="noopener noreferrer">
      {label} ↗
    </a>
  );
  const factsOf = (about: string) =>
    facts
      .filter((f) => f.about === about)
      .map((f) => (
        <li key={f.en}>
          {f[written]} <small className="muted">({day(f.at)})</small> {link(f.source, t.mkSource)}
        </li>
      ));
  const filters = (
    <div className="filters">
      <input
        type="search"
        aria-label={t.sysFilter}
        placeholder={t.sysFilter}
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      <select aria-label={t.mkCountry} value={country} onChange={(e) => setCountry(e.target.value)}>
        <option value="">{t.mkAnyCountry}</option>
        {countries.map((c) => (
          <option key={c.code} value={c.code}>
            {c.name}
          </option>
        ))}
      </select>
      {tab === 'providers' && (
        <select
          aria-label={t.mkService}
          value={service}
          onChange={(e) => setService(e.target.value)}
        >
          <option value="">{t.mkAnyService}</option>
          {['vps', 'cloud', 'dedicated', 'web', 'domains', 'storage', 'paas'].map((s) => (
            <option key={s} value={s}>
              {words['ms_' + s]}
            </option>
          ))}
        </select>
      )}
      {tab === 'servers' && (
        <select
          aria-label={t.mkMemory}
          value={memory}
          onChange={(e) => setMemory(Number(e.target.value))}
        >
          <option value={0}>{t.mkAnyMemory}</option>
          {[1, 2, 4, 8, 16, 32].map((n) => (
            <option key={n} value={n}>
              {n} GB+
            </option>
          ))}
        </select>
      )}
      <select
        aria-label={t.mkCurrency}
        value={currency}
        onChange={(e) => setCurrency(e.target.value)}
      >
        {[...new Set(['USD', 'EUR', 'ARS', ...Object.keys(rates).sort()])].map((c) => (
          <option key={c}>{c}</option>
        ))}
      </select>
    </div>
  );

  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.market}</h1>
          <p>{t.mkSub}</p>
        </div>
        {!demo && (
          <button className="secondary" disabled={busy || !data} onClick={refresh}>
            ↻ {busy ? t.mkUpdating : t.mkUpdate}
          </button>
        )}
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {said && (
        <div className="success" role="status">
          {t.mkAdded} {said}
        </div>
      )}
      <p className="muted tiny">
        {updated ? t.mkUpdated + ' ' + day(updated) + '.' : t.mkNever} {!demo && t.mkContacts}{' '}
        {failed.length > 0 && (
          <b>
            {t.mkFailed} {failed.map(([n]) => n).join(', ')}.
          </b>
        )}
      </p>
      <div className="tabs market-tabs" role="group" aria-label={t.market}>
        {(
          [
            ['servers', t.mkServers],
            ['providers', t.mkProviders + ' (' + all.length + ')'],
            ['domains', t.mkDomains],
            ['countries', t.mkCountries],
            ['planner', t.mkPlanner],
          ] as const
        )
          .filter(([id]) => !demo || id !== 'domains')
          .map(([id, label]) => (
            <button
              key={id}
              aria-pressed={tab === id}
              className={'small ' + (tab === id ? 'active' : '')}
              onClick={() => {
                setTab(id);
                setSaid('');
                setText('');
              }}
            >
              {label}
            </button>
          ))}
      </div>

      {tab === 'servers' && (
        <section className="panel">
          <div className="panel-head">
            <p className="muted tiny">{t.mkServersHelp}</p>
            {filters}
          </div>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>{t.mkProvider}</th>
                  <th>CPU</th>
                  <th>{t.memory}</th>
                  <th>{t.disk}</th>
                  <th>{t.mkPerMonth}</th>
                  <th>{t.mkPerGb}</th>
                  <th>{t.mkOrigin}</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {shownOffers.slice(0, 200).map((o) => {
                  const n = inCurrency(o);
                  const p = named.get(o.provider);
                  return (
                    <tr key={o.provider + o.plan}>
                      <td>
                        <b>{p?.name}</b>
                        <small className="muted block">{o.plan}</small>
                      </td>
                      <td>{o.cpu || '—'}</td>
                      <td>{o.memory ? o.memory + ' GB' : '—'}</td>
                      <td>{o.disk ? o.disk + ' GB' : '—'}</td>
                      <td>
                        <b>{n === null ? money(o.amount, o.currency) : money(n, currency)}</b>
                        {o.currency !== currency && n !== null && (
                          <small className="muted block">{money(o.amount, o.currency)}</small>
                        )}
                        {o.renewal !== o.amount && (
                          <small className="block market-warn">
                            {t.mkThen} {money(o.renewal, o.currency)} ({o.term} {t.mkMonths})
                          </small>
                        )}
                        {o.note && (
                          <small className="block market-warn">
                            {o.note === 'stock' ? t.mkStock : t.mkAnnual}
                          </small>
                        )}
                      </td>
                      <td>{n !== null && o.memory ? money(n / o.memory, currency) : '—'}</td>
                      <td>
                        <span className={'pill ' + (o.live ? 'ok' : 'neutral')}>
                          {o.live ? t.mkLive : t.mkChecked}
                        </span>
                        <small className="muted block">
                          {o.at && day(o.at)} {o.source && link(o.source, t.mkSource)}
                        </small>
                      </td>
                      <td>
                        <button
                          className="secondary small"
                          disabled={!notes}
                          onClick={() =>
                            add({
                              label: (p?.name || '') + ' ' + o.plan,
                              amount: o.amount,
                              renewal: o.renewal,
                              every: 'month',
                              term: o.term,
                              currency: o.currency,
                              setup: 0,
                              quantity: 1,
                            })
                          }
                        >
                          {t.mkAdd}
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            {!shownOffers.length && <p className="muted jobs-empty">{t.mkNoOffers}</p>}
          </div>
        </section>
      )}

      {tab === 'providers' && (
        <>
          {compared.length > 1 && (
            <section className="panel" aria-label={t.mkCompare}>
              <div className="panel-head">
                <h2>{t.mkCompare}</h2>
                <button className="small" onClick={() => setCompared([])}>
                  {t.mkClear}
                </button>
              </div>
              <div className="table-scroll">
                <table className="market-compare">
                  <thead>
                    <tr>
                      <th></th>
                      {compared.map((id) => (
                        <th key={id}>{named.get(id)?.name}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {(
                      [
                        [t.mkFrom, (p) => countryName(p.country, lang)],
                        [t.mkCheapest, (p) => priceOf(cheapest(p.id))],
                        [t.mkOffers, (p) => p.services.map((s) => words['ms_' + s]).join(', ')],
                        [t.mkPlaces, (p) => p.places.map((c) => countryName(c, lang)).join(', ')],
                        [
                          t.mkPros,
                          (p) => p.pros.map((x) => '✓ ' + (words['mt_' + x] || x)).join('\n'),
                        ],
                        [
                          t.mkCons,
                          (p) => p.cons.map((x) => '✗ ' + (words['mt_' + x] || x)).join('\n'),
                        ],
                      ] as [string, (p: Provider) => string][]
                    ).map(([label, value]) => (
                      <tr key={label}>
                        <th>{label}</th>
                        {compared.map((id) => (
                          <td key={id}>{named.has(id) && value(named.get(id)!)}</td>
                        ))}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          )}
          <section className="panel">
            <div className="panel-head">
              <p className="muted tiny">
                {t.mkReview} {day(REVIEWED)}. {t.mkCompareHelp}
              </p>
              {filters}
              <button className="secondary" disabled={!notes} onClick={() => setAdding(!adding)}>
                ＋ {t.mkOwn}
              </button>
            </div>
            {adding && (
              <OwnForm
                lang={lang}
                countries={countries}
                onSave={(p) => {
                  void save({ ...notes, own: [...(notes?.own || []), p] });
                  setAdding(false);
                }}
              />
            )}
            <ul className="market-list">
              {shownProviders.map((p) => {
                const on = compared.includes(p.id);
                return (
                  <li key={p.id}>
                    <details>
                      <summary>
                        <b>{p.name}</b>{' '}
                        <span className="muted">
                          {countryName(p.country, lang)} ·{' '}
                          {p.services.map((s) => words['ms_' + s]).join(', ')}
                        </span>
                        {p.cons.includes('sanctions') && (
                          <span className="pill bad">{t.mt_sanctions}</span>
                        )}
                      </summary>
                      <p>{p[written]}</p>
                      <div className="market-exam">
                        <div>
                          <h3>{t.mkPros}</h3>
                          <ul>
                            {p.pros.map((x) => (
                              <li key={x}>✓ {words['mt_' + x] || x}</li>
                            ))}
                          </ul>
                        </div>
                        <div>
                          <h3>{t.mkCons}</h3>
                          <ul>
                            {p.cons.map((x) => (
                              <li key={x}>✗ {words['mt_' + x] || x}</li>
                            ))}
                          </ul>
                        </div>
                      </div>
                      {(factsOf(p.id).length > 0 || factsOf(p.country).length > 0) && (
                        <>
                          <h3>{t.mkFacts}</h3>
                          <ul className="market-facts">
                            {factsOf(p.id)}
                            {factsOf(p.country)}
                          </ul>
                        </>
                      )}
                      <p className="muted tiny">
                        {t.mkCheapest}: {priceOf(cheapest(p.id))} · {t.mkPlaces}:{' '}
                        {p.places
                          .map((c) => (c === 'global' ? t.mkWorld : countryName(c, lang)))
                          .join(', ') || '—'}
                      </p>
                      <div className="action-row">
                        {p.site && link('https://' + p.site, p.site)}
                        {p.own && (
                          <button
                            className="secondary small"
                            onClick={() =>
                              save({ ...notes, own: notes?.own?.filter((x) => x.id !== p.id) })
                            }
                          >
                            {t.disRemove}
                          </button>
                        )}
                      </div>
                    </details>
                    <label className="checkbox-row">
                      <input
                        type="checkbox"
                        checked={on}
                        disabled={!on && compared.length >= 4}
                        onChange={() =>
                          setCompared(on ? compared.filter((x) => x !== p.id) : [...compared, p.id])
                        }
                      />
                      <span>{t.mkCompare}</span>
                    </label>
                  </li>
                );
              })}
              {!shownProviders.length && <li className="muted">{t.mkNoProviders}</li>}
            </ul>
          </section>
        </>
      )}

      {tab === 'domains' && data && (
        <MarketDomains
          data={data}
          currency={currency}
          onCurrency={setCurrency}
          country={country}
          onCountry={setCountry}
          countries={countries}
          canAdd={!!notes}
          onAdd={add}
          money={money}
          lang={lang}
        />
      )}

      {tab === 'countries' && (
        <section className="panel">
          <div className="panel-head">
            <p className="muted tiny">
              {countries.length} {t.mkCountriesHelp}
            </p>
            <input
              type="search"
              aria-label={t.sysFilter}
              placeholder={t.sysFilter}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </div>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>{t.mkCountry}</th>
                  <th>{t.mkDomain}</th>
                  <th>{t.mkLocalProviders}</th>
                  <th>{t.mkWithServers}</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {countries
                  .filter((c) => has(c.name, c.code))
                  .map((c) => {
                    const local = all.filter((p) => p.country === c.code);
                    const inside = all.filter((p) => p.places.includes(c.code));
                    const tld = (data?.tlds || []).find((x) => countryOf(x) === c.code);
                    const sold =
                      tld && (data?.domains[tld] || checkedDomains.some((d) => d.tld === tld));
                    return (
                      <tr key={c.code}>
                        <td>
                          <b>{c.name}</b>
                          {facts
                            .filter((f) => f.about === c.code)
                            .map((f) => (
                              <small key={f.en} className="block market-warn">
                                {f[written]}
                              </small>
                            ))}
                        </td>
                        <td>
                          {tld ? (
                            <>
                              .{tld} <small className="muted">{sold ? t.mkHasPrice : ''}</small>
                              <small className="block">
                                {link(
                                  'https://www.iana.org/domains/root/db/' + tld + '.html',
                                  t.mkRegistry,
                                )}
                              </small>
                            </>
                          ) : (
                            '—'
                          )}
                        </td>
                        <td>{local.map((p) => p.name).join(', ') || '—'}</td>
                        <td>{inside.length || '—'}</td>
                        <td>
                          {(local.length > 0 || inside.length > 0) && (
                            <button
                              className="secondary small"
                              onClick={() => {
                                setCountry(c.code);
                                setText('');
                                setTab('providers');
                              }}
                            >
                              {t.mkSee}
                            </button>
                          )}
                        </td>
                      </tr>
                    );
                  })}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {tab === 'planner' &&
        (notes ? (
          <MarketPlanner
            value={planner}
            onChange={(p) => save({ ...notes, planner: p })}
            rates={rates}
            money={money}
            lang={lang}
          />
        ) : (
          <div className="empty">{t.loading}</div>
        ))}
    </>
  );
}

function OwnForm({
  lang,
  countries,
  onSave,
}: {
  lang: Language;
  countries: { code: string; name: string }[];
  onSave: (p: Provider) => void;
}) {
  const t = copy[lang];
  const [v, setV] = useState({ name: '', site: '', country: 'AR', notes: '', pros: '', cons: '' });
  const list = (s: string) =>
    s
      .split(',')
      .map((x) => x.trim())
      .filter(Boolean);
  const field = (
    key: 'name' | 'site' | 'notes' | 'pros' | 'cons',
    label: string,
    required = false,
  ) => (
    <label>
      {label}
      <input
        required={required}
        maxLength={300}
        value={v[key]}
        onChange={(e) => setV({ ...v, [key]: e.target.value })}
      />
    </label>
  );
  return (
    <form
      className="form-grid market-own"
      onSubmit={(e) => {
        e.preventDefault();
        const site = v.site.trim().replace(/^https?:\/\//, '');
        onSave({
          id: 'own-' + crypto.randomUUID(),
          name: v.name.trim(),
          site: /^[a-z0-9.-]+\.[a-z]{2,}(\/\S*)?$/i.test(site) ? site : '',
          country: v.country,
          services: ['vps'],
          places: [v.country],
          pros: list(v.pros),
          cons: list(v.cons),
          en: v.notes,
          es: v.notes,
          own: true,
        });
      }}
    >
      {field('name', t.name, true)}
      {field('site', t.mkSite)}
      <label>
        {t.mkCountry}
        <select value={v.country} onChange={(e) => setV({ ...v, country: e.target.value })}>
          {countries.map((c) => (
            <option key={c.code} value={c.code}>
              {c.name}
            </option>
          ))}
        </select>
      </label>
      {field('notes', t.mkNotes)}
      {field('pros', t.mkPros + ' (' + t.mkCommas + ')')}
      {field('cons', t.mkCons + ' (' + t.mkCommas + ')')}
      <button className="primary">{t.disSave}</button>
    </form>
  );
}
