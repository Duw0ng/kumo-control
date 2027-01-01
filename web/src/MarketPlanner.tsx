import { useEffect, useRef, useState } from 'react';
import { scenarioCost, type Assumptions, type Item, type Scenario } from './market';
import { copy, type Language } from './i18n';

export interface Planner {
  assumptions: Assumptions;
  scenarios: Scenario[];
}

export function MarketPlanner({
  value,
  onChange,
  rates,
  money,
  lang,
}: {
  value: Planner;
  onChange: (p: Planner) => void;
  rates: Record<string, number>;
  money: (n: number, code: string) => string;
  lang: Language;
}) {
  const t = copy[lang];
  // Typing changes the screen at once and is stored a moment later.
  const [plan, setPlan] = useState(value);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const waiting = useRef<Planner | null>(null);
  const send = useRef(onChange);
  send.current = onChange;
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
      if (waiting.current) send.current(waiting.current);
    },
    [],
  );
  const change = (next: Planner) => {
    setPlan(next);
    waiting.current = next;
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      waiting.current = null;
      send.current(next);
    }, 700);
  };
  const a = plan.assumptions;
  const set = (x: Partial<Assumptions>) => change({ ...plan, assumptions: { ...a, ...x } });
  const setScenario = (s: Scenario) =>
    change({ ...plan, scenarios: plan.scenarios.map((x) => (x.id === s.id ? s : x)) });
  const results = plan.scenarios.map((s) => ({ s, ...scenarioCost(s, a, rates) }));
  const top = Math.max(...results.map((r) => r.total), 0.01);
  const complete = results.filter((r) => !r.missing.length && r.s.items.length);
  const best = complete.length > 1 ? complete.reduce((x, y) => (y.total < x.total ? y : x)) : null;
  const number = (
    label: string,
    n: number,
    apply: (n: number) => void,
    max = 1e9,
    step: number | 'any' = 'any',
  ) => (
    <input
      type="number"
      aria-label={label}
      min={0}
      max={max}
      step={step}
      value={n}
      onChange={(e) => apply(Math.min(max, Math.max(0, Number(e.target.value) || 0)))}
    />
  );
  const codes = [...new Set(['USD', 'EUR', 'ARS', a.currency, ...Object.keys(rates).sort()])];
  const money2 = (label: string, code: string, apply: (c: string) => void) => (
    <select aria-label={label} value={code} onChange={(e) => apply(e.target.value)}>
      {[...new Set([code, ...codes])].map((c) => (
        <option key={c}>{c}</option>
      ))}
    </select>
  );
  return (
    <>
      <section className="panel import-panel">
        <p className="muted tiny">{t.plHelp}</p>
        <div className="form-grid market-assume">
          <label>
            {t.plYears}
            {number(
              t.plYears,
              a.years,
              (n) => set({ years: Math.min(15, Math.max(1, Math.round(n))) }),
              15,
              1,
            )}
          </label>
          <label>
            {t.mkCurrency}
            {money2(t.mkCurrency, a.currency, (currency) => set({ currency }))}
          </label>
          <label>
            {t.plGrowth}
            {number(t.plGrowth, a.growth, (growth) => set({ growth }), 1000)}
          </label>
          <label>
            {t.plTax}
            {number(t.plTax, a.tax, (tax) => set({ tax }), 1000)}
          </label>
        </div>
        {!Object.keys(rates).length && <p className="warning-box">⚠ {t.plNoRates}</p>}
      </section>
      {results.length > 0 && (
        <section className="panel" aria-label={t.plResult}>
          <div className="panel-head">
            <h2>{t.plResult}</h2>
          </div>
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>{t.plOption}</th>
                  {Array.from({ length: a.years }, (_, i) => (
                    <th key={i}>
                      {t.plYear} {i + 1}
                    </th>
                  ))}
                  <th>{t.dmTotal.replace(':', '')}</th>
                </tr>
              </thead>
              <tbody>
                {results.map((r) => (
                  <tr key={r.s.id}>
                    <td>
                      <b>{r.s.name}</b>
                      {best?.s.id === r.s.id && <span className="pill ok">{t.plCheapest}</span>}
                      <span className="market-bar" aria-hidden="true">
                        <span style={{ width: (r.total / top) * 100 + '%' }} />
                      </span>
                      {r.missing.length > 0 && (
                        <small className="block market-warn">
                          {t.plMissing} {r.missing.join(', ')}
                        </small>
                      )}
                    </td>
                    {r.years.map((y, i) => (
                      <td key={i}>{money(y, a.currency)}</td>
                    ))}
                    <td>
                      <b>{money(r.total, a.currency)}</b>
                      <small className="muted block">
                        {money(r.total / a.years / 12, a.currency)} / {t.mkMonth}
                      </small>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
      {plan.scenarios.map((s) => {
        const setItem = (i: Item) =>
          setScenario({ ...s, items: s.items.map((x) => (x.id === i.id ? i : x)) });
        return (
          <section className="panel" key={s.id} aria-label={s.name}>
            <div className="panel-head">
              <input
                aria-label={t.plOption}
                maxLength={60}
                value={s.name}
                onChange={(e) => setScenario({ ...s, name: e.target.value })}
              />
              <div className="action-row">
                <button
                  className="secondary small"
                  onClick={() =>
                    change({
                      ...plan,
                      scenarios: [
                        ...plan.scenarios,
                        {
                          id: crypto.randomUUID(),
                          name: s.name + ' (2)',
                          items: s.items.map((i) => ({ ...i, id: crypto.randomUUID() })),
                        },
                      ],
                    })
                  }
                >
                  {t.plCopy}
                </button>
                <button
                  className="secondary small"
                  onClick={() =>
                    change({ ...plan, scenarios: plan.scenarios.filter((x) => x.id !== s.id) })
                  }
                >
                  {t.disRemove}
                </button>
              </div>
            </div>
            <div className="table-scroll">
              <table className="market-items">
                <thead>
                  <tr>
                    <th>{t.plWhat}</th>
                    <th>{t.plFirst}</th>
                    <th>{t.plTerm}</th>
                    <th>{t.plThen}</th>
                    <th>{t.plEvery}</th>
                    <th>{t.mkCurrency}</th>
                    <th>{t.plSetup}</th>
                    <th>{t.plQuantity}</th>
                    <th></th>
                  </tr>
                </thead>
                <tbody>
                  {s.items.map((i) => (
                    <tr key={i.id}>
                      <td>
                        <input
                          aria-label={t.plWhat}
                          value={i.label}
                          maxLength={120}
                          onChange={(e) => setItem({ ...i, label: e.target.value })}
                        />
                      </td>
                      <td>{number(t.plFirst, i.amount, (amount) => setItem({ ...i, amount }))}</td>
                      <td>
                        {number(
                          t.plTerm,
                          i.term,
                          (term) => setItem({ ...i, term: Math.round(term) }),
                          240,
                          1,
                        )}
                      </td>
                      <td>
                        {number(t.plThen, i.renewal, (renewal) => setItem({ ...i, renewal }))}
                      </td>
                      <td>
                        <select
                          aria-label={t.plEvery}
                          value={i.every}
                          onChange={(e) =>
                            setItem({ ...i, every: e.target.value as Item['every'] })
                          }
                        >
                          <option value="month">{t.mkMonth}</option>
                          <option value="year">{t.mkYear}</option>
                        </select>
                      </td>
                      <td>
                        {money2(t.mkCurrency, i.currency, (currency) =>
                          setItem({ ...i, currency }),
                        )}
                      </td>
                      <td>{number(t.plSetup, i.setup, (setup) => setItem({ ...i, setup }))}</td>
                      <td>
                        {number(
                          t.plQuantity,
                          i.quantity,
                          (q) => setItem({ ...i, quantity: Math.round(q) }),
                          1000,
                          1,
                        )}
                      </td>
                      <td>
                        <button
                          className="secondary small"
                          aria-label={t.disRemove + ' ' + i.label}
                          onClick={() =>
                            setScenario({ ...s, items: s.items.filter((x) => x.id !== i.id) })
                          }
                        >
                          ×
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <button
              className="small accent-text"
              onClick={() =>
                setScenario({
                  ...s,
                  items: [
                    ...s.items,
                    {
                      id: crypto.randomUUID(),
                      label: '',
                      amount: 0,
                      renewal: 0,
                      every: 'month',
                      term: 0,
                      currency: a.currency,
                      setup: 0,
                      quantity: 1,
                    },
                  ],
                })
              }
            >
              ＋ {t.plAddItem}
            </button>
          </section>
        );
      })}
      <button
        className="secondary"
        disabled={plan.scenarios.length >= 8}
        onClick={() =>
          change({
            ...plan,
            scenarios: [
              ...plan.scenarios,
              {
                id: crypto.randomUUID(),
                name: t.plOption + ' ' + (plan.scenarios.length + 1),
                items: [],
              },
            ],
          })
        }
      >
        ＋ {t.plAddOption}
      </button>
    </>
  );
}
