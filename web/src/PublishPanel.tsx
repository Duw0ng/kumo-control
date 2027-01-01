import { Fragment, useCallback, useEffect, useRef, useState } from 'react';
import type { Server } from './types';
import type { Place } from './DomainsPage';
import { api } from './api';
import { ApiError, formatApiError } from './api-errors';
import { AskDialog } from './AskDialog';
import { Certificates } from './Certificates';
import {
  fullName,
  isAddress,
  isPrivate,
  nameState,
  targets,
  type DnsRecord,
  type ProxyInfo,
  type Site,
  type SiteCheck,
  type SiteResult,
  type Target,
} from './domains';
import { copy, type Language } from './i18n';

type Extra = { sub: string; zone: string; same: boolean };

export function PublishPanel({
  servers,
  selected,
  onSelect,
  onEnable,
  onRun,
  round,
  places,
  zone,
  onZone,
  book,
  onRecords,
  onConnect,
  lang,
}: {
  servers: Server[];
  selected: string;
  onSelect: (id: string) => void;
  onEnable: (s: Server) => void;
  onRun: (server: string, project: string) => void;
  round: number; // changes when a Compose window opens or closes
  places: Place[];
  zone: string;
  onZone: (id: string) => void;
  book: Record<string, DnsRecord[]>; // records of each domain
  onRecords: (zone: string) => Promise<void>;
  onConnect: () => void;
  lang: Language;
}) {
  const t = copy[lang];
  const server = servers.find((s) => s.id === selected);
  const allowed = !!server?.terminal && !!server.control;
  const [proxy, setProxy] = useState<ProxyInfo | null>(null);
  const [options, setOptions] = useState<Target[]>([]);
  const [target, setTarget] = useState('');
  const [port, setPort] = useState('');
  const [sub, setSub] = useState('');
  const [extra, setExtra] = useState<Extra[]>([]); // other names of the same page
  const [address, setAddress] = useState('');
  const [secure, setSecure] = useState(false);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');
  const [result, setResult] = useState<{ host: string; site: SiteResult; names: string[] } | null>(
    null,
  );
  const [checks, setChecks] = useState<Record<string, SiteCheck | 'busy'>>({});
  const [removing, setRemoving] = useState('');
  const [joining, setJoining] = useState<Site[] | null>(null);
  const pending = useRef<Site[] | null>(null); // published again when its plan closes
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const load = useCallback(async () => {
    if (!allowed) return;
    try {
      const [p, snapshot] = await Promise.all([api.proxy(selected), api.snapshot(selected)]);
      setProxy(p);
      setOptions(
        targets(snapshot.containers).filter((x) => !p.container || x.container !== p.name),
      );
    } catch (e) {
      setError(formatApiError(e, lang));
    }
  }, [allowed, selected, lang]);
  useEffect(() => {
    setProxy(null);
    setOptions([]);
    setTarget('');
    setResult(null);
    setChecks({});
    setError('');
    setAddress(server && isAddress(server.host) && !isPrivate(server.host) ? server.host : '');
  }, [selected]);
  useEffect(() => void load(), [load, round]);

  // What one name needs. Without a domain of the accounts it is written whole.
  const look = (sub: string, zone: string) => {
    const place = places.find((p) => p.zone.id === zone);
    const host = sub.trim() ? fullName(sub, place?.zone.name || '') : '';
    const records = place && book[place.zone.id];
    return {
      host,
      place,
      waiting: !!place && !records,
      state: records && host && isAddress(address) ? nameState(records, host, address) : null,
      taken: !!host && !!proxy?.others.includes(host),
      already: proxy?.sites.find((s) => s.host === host),
    };
  };
  const [loose, setLoose] = useState(false); // the main name is of no account
  const main = look(sub, loose ? '' : zone);
  const names = [main, ...extra.map((x) => look(x.sub, x.zone))];
  const host = main.host;
  const needed = names.flatMap((n) => (n.waiting ? [n.place!.zone.id] : [])).join();
  useEffect(() => {
    for (const id of new Set(needed.split(',').filter(Boolean))) void onRecords(id);
  }, [needed]);
  const [container, inside] = target.split('|');
  const number = container === undefined || target === ':' ? Number(port) : Number(inside);
  const valid =
    !!target &&
    number > 0 &&
    number < 65536 &&
    names.every(
      (n) => n.host && !n.taken && n.state?.state !== 'elsewhere' && (!n.place || n.state),
    ) &&
    new Set(names.map((n) => n.host)).size === names.length;

  // The certificate arrives some seconds later: look a few times.
  const check = async (name: string, times = 1) => {
    setChecks((c) => ({ ...c, [name]: 'busy' }));
    for (let i = 0; i < times; i++) {
      let answer: SiteCheck;
      try {
        answer = await api.checkSite(name);
      } catch (e) {
        if (alive.current) {
          setError(formatApiError(e, lang));
          setChecks(({ [name]: _, ...rest }) => rest);
        }
        return;
      }
      if (!alive.current) return;
      if (answer.ok || i === times - 1) {
        setChecks((c) => ({ ...c, [name]: answer }));
        return;
      }
      await new Promise((done) => setTimeout(done, 5000));
      if (!alive.current) return;
    }
  };
  const request = (s: Site) => {
    const cut = s.target.lastIndexOf(':');
    return {
      host: s.host,
      container: s.redirect ? '' : s.target.slice(0, cut),
      port: s.redirect ? 0 : Number(s.target.slice(cut + 1)),
      tls: s.tls,
      redirect: s.redirect || '',
    };
  };
  const publish = async () => {
    setError('');
    setResult(null);
    const at = (target === ':' ? '' : container) + ':' + number;
    const made: Site[] = names.map((n, i) => ({
      host: n.host,
      target: at,
      tls: secure,
      redirect: i && !extra[i - 1]!.same ? host : undefined,
    }));
    let created = false;
    try {
      // First every record: the certificates are asked for as soon as each name
      // is published, and need it to exist.
      for (const n of names)
        if (n.state?.state === 'missing' && n.place) {
          setBusy(t.pbBusyDns);
          await api.createRecord(n.place.account, n.place.zone.id, {
            id: '',
            type: address.includes(':') ? 'AAAA' : 'A',
            name: n.host,
            content: address,
            ttl: 1,
            priority: 0,
            proxied: false,
            comment: 'Kumo',
            revision: '',
          });
          created = true;
        }
      for (const id of new Set(names.flatMap((n) => (n.place ? [n.place.zone.id] : []))))
        await onRecords(id);
      await send(made);
      setSub('');
      setExtra([]);
    } catch (e) {
      // The proxy cannot reach it: offer the solution instead of an error.
      if (e instanceof ApiError && e.code === 'site_closed' && fixable(made[0])) setJoining(made);
      else setError(formatApiError(e, lang) + (created ? ' ' + t.pbDnsStays : ''));
    } finally {
      setBusy('');
    }
  };
  // Publishes the main name and then the others, which may lead to it.
  const send = async (list: Site[]) => {
    setBusy(t.pbBusyProxy);
    const site = await api.publish(selected, request(list[0]!));
    setResult({ host: list[0]!.host, site, names: [] });
    try {
      for (const x of list.slice(1)) {
        await api.publish(selected, request(x));
        setResult((r) => r && { ...r, names: [...r.names, x.host] });
      }
    } finally {
      await load();
      setBusy('');
    }
    if (site.reachable === false && fixable(list[0])) setJoining(list);
    else for (const x of list) void check(x.host, 8);
  };
  // Same site, new way in: once the project shares the proxy's network.
  const republish = async (list: Site[]) => {
    setError('');
    setResult(null);
    try {
      await send(list);
      setSub('');
      setExtra([]);
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy('');
    }
  };
  useEffect(() => {
    if (round || !pending.current) return;
    const s = pending.current;
    pending.current = null;
    void republish(s);
  }, [round]);
  const fixable = (s: Site | undefined) =>
    !!s &&
    !!proxy?.ready &&
    proxy.container &&
    !proxy.own &&
    !s.redirect &&
    !s.target.startsWith(':');
  const install = async () => {
    setError('');
    setBusy(t.loading);
    try {
      if (!proxy?.installed) await api.installProxy(selected);
      onRun(selected, 'kumo-proxy');
    } catch (e) {
      if (e instanceof ApiError && e.code === 'import_exists') onRun(selected, 'kumo-proxy');
      else setError(formatApiError(e, lang));
    } finally {
      setBusy('');
    }
  };
  const reasons: Record<string, string> = {
    config_inside: t.pxInside,
    nginx_container: t.pxNginxContainer,
    unknown_proxy: t.pxUnknown,
    needs_sudo: t.pxSudo,
    config_unreadable: t.pxUnreadable,
    nginx_layout: t.pxLayout,
    config_format: t.pxFormat,
  };
  const kinds = { none: '', caddy: 'Caddy', nginx: 'nginx', other: t.pxOther };
  const verdict = (site: Site) => {
    const c = checks[site.host];
    if (!c) return null;
    if (c === 'busy') return <span className="pill neutral">{t.pbChecking}</span>;
    if (c.ok) return <span className="pill ok">✓ {t.pbWorks}</span>;
    const why: Record<string, string> = {
      dns: t.pbWhyDns,
      certificate: t.pbWhyCertificate,
      timeout: t.pbWhyTimeout,
      connection: t.pbWhyConnection,
      http: t.pbWhyHttp + ' (' + c.status + ')',
    };
    return (
      <p className="warning-box">
        ⚠ {why[c.error || ''] || c.error}
        {c.addresses.length > 0 && <span className="mono"> {c.addresses.join(', ')}</span>}{' '}
        {c.error === 'http' && fixable(site) && (
          <button className="primary small" onClick={() => setJoining([site])}>
            {t.pbJoin}
          </button>
        )}
      </p>
    );
  };
  const zones = (value: string, onPick: (id: string) => void) => (
    <label>
      {t.dnZone}
      <select value={value} onChange={(e) => onPick(e.target.value)}>
        {places.map((p) => (
          <option key={p.zone.id} value={p.zone.id}>
            {p.zone.name}
          </option>
        ))}
        <option value="">{t.pbOtherDomain}</option>
      </select>
    </label>
  );
  const plan = (n: ReturnType<typeof look>, i: number) => (
    <>
      <li>
        <strong className="mono">https://{n.host}</strong>
        {i > 0 && (
          <span className="muted tiny">
            {extra[i - 1]!.same ? t.pbSame : t.dlGoes + ' ' + host}
          </span>
        )}
      </li>
      {n.taken ? (
        <li>⚠ {t.pbTaken}</li>
      ) : names.findIndex((x) => x.host === n.host) !== i ? (
        <li>⚠ {t.pbTwice}</li>
      ) : n.state?.state === 'elsewhere' ? (
        <li>
          ⚠ {t.pbElsewhere}{' '}
          <span className="mono">
            {n.state.record.type} {n.state.record.content}
          </span>
        </li>
      ) : n.state?.state === 'missing' ? (
        <li>
          ＋ {t.pbCreates} <span className="mono">{n.host + ' → ' + address}</span>
        </li>
      ) : n.state ? (
        <li>✓ {n.state.state === 'ready' ? t.pbReady : t.pbWildcard}</li>
      ) : n.place ? (
        <li className="muted">{t.loading}</li>
      ) : (
        <li>
          ⚠ {t.pbByHand}{' '}
          <span className="mono">
            {n.host} → {address || '…'}
          </span>{' '}
          <button type="button" className="small accent-text" onClick={onConnect}>
            {t.dnConnect}
          </button>
        </li>
      )}
      {n.already && <li>↻ {t.pbReplaces + ' ' + n.already.target}</li>}
    </>
  );
  return (
    <>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      <div className="form-grid page-filter">
        <label>
          {t.servers}
          <select value={selected} onChange={(e) => onSelect(e.target.value)}>
            {servers.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </label>
      </div>
      {!server ? (
        <div className="empty">{t.imNoServer}</div>
      ) : !allowed ? (
        <div className="empty">
          <p>{server.terminal ? t.cmNeedsControl : t.cmNeedsTerminal}</p>
          {!server.terminal && (
            <button className="primary" onClick={() => onEnable(server)}>
              {t.cmGrant}
            </button>
          )}
        </div>
      ) : !proxy ? (
        !error && <div className="empty">{t.pxLooking}</div>
      ) : (
        <>
          <section className="panel import-panel" aria-label={t.pxTitle}>
            <div className="panel-head">
              <div>
                <h2>{t.pxTitle}</h2>
                {proxy.kind === 'none' ? (
                  <p>{t.pxNone}</p>
                ) : (
                  <p>
                    <b>{kinds[proxy.kind]}</b>{' '}
                    {proxy.name && proxy.name !== proxy.kind && proxy.name} ·{' '}
                    {proxy.own ? t.pxOwn : proxy.container ? t.pxContainer : t.pxSystem}
                  </p>
                )}
              </div>
              <button className="secondary small" onClick={() => void load()}>
                ↻ {t.refresh}
              </button>
            </div>
            {proxy.kind === 'none' && (
              <>
                <p className="muted tiny">{t.pxInstallHelp}</p>
                <div className="modal-footer">
                  <button className="primary" disabled={!!busy} onClick={install}>
                    {proxy.installed ? t.pxStart : t.pxInstall}
                  </button>
                </div>
              </>
            )}
            {proxy.ready && (
              <p className="muted tiny">
                {t.pxChanges} <span className="mono">{proxy.config}</span>.{' '}
                {proxy.privilege && t.pxUsesSudo} {!proxy.https && t.pxNoCertbot}
              </p>
            )}
            {proxy.kind !== 'none' && !proxy.ready && (
              <p className="warning-box">⚠ {reasons[proxy.reason || ''] || proxy.reason}</p>
            )}
            {proxy.others.length > 0 && (
              <p className="muted tiny">
                {t.pxOthers} <span className="mono">{proxy.others.join(', ')}</span>
              </p>
            )}
          </section>
          {proxy.ready && (
            <section className="panel import-panel" aria-label={t.pbNew}>
              <div className="panel-head">
                <h2>{t.pbNew}</h2>
              </div>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  void publish();
                }}
              >
                <div className="form-grid">
                  <label>
                    {t.pbWhat}
                    <select required value={target} onChange={(e) => setTarget(e.target.value)}>
                      <option value="">{t.pbChoose}</option>
                      {options.map((o) => (
                        <option key={o.container + o.port} value={o.container + '|' + o.port}>
                          {o.container} · {o.port}
                          {o.open ? ' → ' + o.open : ' (' + t.pbInternal + ')'}
                        </option>
                      ))}
                      <option value=":">{t.pbPort}</option>
                    </select>
                  </label>
                  {target === ':' && (
                    <label>
                      {t.pbPortNumber}
                      <input
                        required
                        inputMode="numeric"
                        pattern="[0-9]{1,5}"
                        value={port}
                        onChange={(e) => setPort(e.target.value)}
                      />
                    </label>
                  )}
                  <label>
                    {main.place ? t.pbSub : t.pbName}
                    <input
                      required
                      autoComplete="off"
                      spellCheck={false}
                      placeholder={main.place ? 'app' : 'app.example.com'}
                      value={sub}
                      onChange={(e) => setSub(e.target.value)}
                    />
                  </label>
                  {places.length > 0 &&
                    zones(loose ? '' : zone, (id) => {
                      setLoose(!id);
                      if (id) onZone(id);
                    })}
                  <label>
                    {t.pbAddress}
                    <input
                      required
                      value={address}
                      spellCheck={false}
                      onChange={(e) => setAddress(e.target.value.trim())}
                    />
                  </label>
                </div>
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={secure}
                    onChange={(e) => setSecure(e.target.checked)}
                  />
                  <span>{t.pbSecure}</span>
                </label>
                {extra.map((x, i) => {
                  const change = (part: Partial<Extra>) =>
                    setExtra(extra.map((y, n) => (n === i ? { ...y, ...part } : y)));
                  return (
                    <div className="form-grid extra-name" key={i}>
                      <label>
                        {t.pbExtra}
                        <input
                          required
                          autoComplete="off"
                          spellCheck={false}
                          placeholder={x.zone ? 'www' : 'www.example.com'}
                          value={x.sub}
                          onChange={(e) => change({ sub: e.target.value })}
                        />
                      </label>
                      {places.length > 0 && zones(x.zone, (id) => change({ zone: id }))}
                      <label>
                        {t.pbDoes}
                        <select
                          value={x.same ? 'same' : 'redirect'}
                          onChange={(e) => change({ same: e.target.value === 'same' })}
                        >
                          <option value="redirect">{t.pbRedirects}</option>
                          <option value="same">{t.pbSame}</option>
                        </select>
                      </label>
                      <button
                        type="button"
                        className="secondary small"
                        aria-label={t.pbExtraRemove + ' ' + (i + 1)}
                        onClick={() => setExtra(extra.filter((_, n) => n !== i))}
                      >
                        {t.pbExtraRemove}
                      </button>
                    </div>
                  );
                })}
                {extra.length < 9 && (
                  <button
                    type="button"
                    className="secondary small extra-add"
                    onClick={() =>
                      setExtra([
                        ...extra,
                        { sub: extra.length ? '' : 'www', zone: loose ? '' : zone, same: false },
                      ])
                    }
                  >
                    + {t.pbExtraAdd}
                  </button>
                )}
                {names.some((n) => n.host) && (
                  <ul className="compose-changes publish-plan">
                    {names.map((n, i) => n.host && <Fragment key={i}>{plan(n, i)}</Fragment>)}
                  </ul>
                )}
                {proxy.https && <p className="muted tiny">{t.pbTerms}</p>}
                <div className="modal-footer">
                  <button className="primary" disabled={!valid || !!busy}>
                    {busy || t.pbPublish}
                  </button>
                </div>
              </form>
              {result && (
                <div role="status">
                  <p className="success">
                    {t.pbDone}{' '}
                    <a href={'https://' + result.host} target="_blank" rel="noreferrer">
                      {result.host}
                    </a>
                    {result.names.length > 0 && <span>{result.names.join(' · ')}</span>}
                  </p>
                  {result.site.reachable === false && (
                    <p className="warning-box">
                      ⚠ {t.pbUnreachable} <span className="mono">{result.site.upstream}</span>{' '}
                      {fixable(proxy.sites.find((s) => s.host === result.host)) && (
                        <button
                          className="primary small"
                          onClick={() =>
                            setJoining([proxy.sites.find((s) => s.host === result.host)!])
                          }
                        >
                          {t.pbJoin}
                        </button>
                      )}
                    </p>
                  )}
                  {result.site.https === 'unavailable' && (
                    <p className="warning-box">⚠ {t.pbNoHttps}</p>
                  )}
                  {result.site.https === 'failed' && (
                    <p className="warning-box">
                      ⚠ {t.pbHttpsFailed} <span className="mono">{result.site.detail}</span>
                    </p>
                  )}
                </div>
              )}
            </section>
          )}
          {proxy.kind !== 'none' && (
            <section className="panel import-panel" aria-label={t.pbSites}>
              <div className="panel-head">
                <h2>
                  {t.pbSites} <span className="count">{proxy.sites.length}</span>
                </h2>
              </div>
              <ul className="compose-changes import-list">
                {proxy.sites.map((s) => (
                  <li key={s.host}>
                    <strong>
                      <a href={'https://' + s.host} target="_blank" rel="noreferrer">
                        {s.host}
                      </a>
                      <small className="muted mono"> → {s.target}</small>
                    </strong>
                    <div className="action-row">
                      <button
                        className="secondary small"
                        disabled={checks[s.host] === 'busy'}
                        onClick={() => void check(s.host)}
                      >
                        {t.pbCheck}
                      </button>
                      <button
                        className="danger-outline small"
                        disabled={!proxy.ready}
                        onClick={() => setRemoving(s.host)}
                      >
                        {t.pbRemove}
                      </button>
                    </div>
                    {verdict(s)}
                  </li>
                ))}
                {!proxy.sites.length && <li className="muted">{t.pbNone}</li>}
              </ul>
              {server && proxy.sites.length + proxy.others.length > 0 && (
                <Certificates server={server} lang={lang} />
              )}
            </section>
          )}
        </>
      )}
      {joining && (
        <AskDialog
          title={t.pbJoin}
          action={t.pbJoinAction}
          lang={lang}
          run={async () => {
            const at = joining[0]!.target.slice(0, joining[0]!.target.lastIndexOf(':'));
            try {
              const { project } = await api.joinProxy(selected, at);
              setJoining(null);
              pending.current = joining;
              onRun(selected, project);
            } catch (e) {
              return formatApiError(e, lang);
            }
            return '';
          }}
          onClose={() => setJoining(null)}
        >
          <p className="mono">{joining[0]!.target}</p>
          <p>{t.pbJoinHelp}</p>
          <p className="muted tiny">{t.pbJoinHow}</p>
        </AskDialog>
      )}
      {removing && (
        <AskDialog
          title={t.pbRemove}
          action={t.pbRemove}
          lang={lang}
          run={async () => {
            try {
              await api.unpublish(selected, removing);
            } catch (e) {
              return formatApiError(e, lang);
            }
            setRemoving('');
            setResult(null);
            await load();
            return '';
          }}
          onClose={() => setRemoving('')}
        >
          <p className="mono">{removing}</p>
          <p>{t.pbRemoveHelp}</p>
        </AskDialog>
      )}
    </>
  );
}
