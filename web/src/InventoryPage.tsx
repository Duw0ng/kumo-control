import { useEffect, useRef, useState } from 'react';
import type { Action, Container, Inventory, ResourceChange, Server } from './types';
import { canAction } from './job-state';
import { api } from './api';
import { formatApiError } from './api-errors';
import { openLive } from './live';
import { formatBytes } from './usage';
import { summarize } from './inventory';
import { demoInventory } from './demo';
import { copy, type Language } from './i18n';

interface Question {
  title: string;
  target: string;
  help: string;
  changes: ResourceChange[];
  type?: string; // name to write before confirming
  create?: 'volume' | 'network';
  connect?: Inventory['networks'][number];
}

type Tab = 'containers' | 'images' | 'volumes' | 'networks';

export function InventoryPage({
  servers,
  selected,
  onSelect,
  control,
  containers,
  busy,
  onAction,
  onChanged,
  demo,
  lang,
}: {
  servers: Server[];
  selected: string;
  onSelect: (id: string) => void;
  control: boolean;
  containers: Container[];
  busy: boolean;
  onAction: (c: Container, action: Action) => void;
  onChanged: () => void;
  demo: boolean;
  lang: Language;
}) {
  const t = copy[lang];
  const [data, setData] = useState<Inventory | null>(null);
  const [error, setError] = useState('');
  const [tab, setTab] = useState<Tab>('images');
  const [unusedOnly, setUnusedOnly] = useState(false);
  const [round, setRound] = useState(0);
  const [sizes, setSizes] = useState<Record<string, number> | null>(null);
  const [measuring, setMeasuring] = useState(false);
  const [ask, setAsk] = useState<Question | null>(null);
  const [typed, setTyped] = useState('');
  const [internal, setInternal] = useState(false);
  const [sending, setSending] = useState(false);
  const [failure, setFailure] = useState('');
  const [note, setNote] = useState('');
  const [marked, setMarked] = useState<string[]>([]);
  const allowed = control && !demo;
  const stopMeasure = useRef<(() => void) | null>(null);

  useEffect(() => {
    let active = true;
    setData(null);
    setSizes(null);
    setError('');
    setMarked([]);
    if (demo) setData(demoInventory());
    else if (selected)
      api
        .inventory(selected)
        .then((d) => active && setData(d))
        .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
      stopMeasure.current?.();
      stopMeasure.current = null;
      setMeasuring(false);
    };
  }, [selected, demo, round]);

  const measure = () => {
    setMeasuring(true);
    setError('');
    const finish = (message: string) => {
      stopMeasure.current?.();
      stopMeasure.current = null;
      setMeasuring(false);
      setError(message);
    };
    stopMeasure.current = openLive(
      '/servers/' + encodeURIComponent(selected) + '/volume-sizes/stream',
      () => lang,
      {
        message: (m) => {
          if (m.type !== 'sizes') return;
          setSizes(m.sizes || {});
          finish('');
        },
        // A heavy read is not repeated by itself.
        status: (s, detail) => {
          if (s === 'retrying' || s === 'ended') setTimeout(() => finish(detail));
        },
      },
    );
  };
  const open = (q: Question) => {
    setTyped('');
    setInternal(false);
    setFailure('');
    setNote('');
    setAsk(q);
  };
  const send = async (q: Question) => {
    setSending(true);
    setFailure('');
    let done = 0;
    try {
      const list: ResourceChange[] = q.create
        ? [{ kind: q.create, action: 'create', name: typed.trim(), internal }]
        : q.connect
          ? [{ kind: 'network', action: 'connect', id: q.connect.id, container: typed }]
          : q.changes;
      for (const change of list) {
        await api.changeResource(selected, change, q.type ? typed : '');
        done++;
      }
      setNote(list.length > 1 ? done + ' ' + t.rsRemoved : t.rsDone);
      setAsk(null);
      setRound((n) => n + 1);
      onChanged();
    } catch (e) {
      setFailure((done ? done + ' ' + t.rsRemoved + '. ' : '') + formatApiError(e, lang));
      if (done) setRound((n) => n + 1);
    } finally {
      setSending(false);
    }
  };
  const remove = (
    kind: ResourceChange['kind'],
    id: string,
    name: string,
    help: string,
    type = false,
  ) => (
    <button
      className="small"
      onClick={() =>
        open({
          title: t.rsRemove,
          target: name,
          help,
          type: type ? name : undefined,
          changes: [{ kind, action: 'remove', id }],
        })
      }
    >
      {t.rsRemove}
    </button>
  );
  const sum = data && summarize(data, sizes);
  const users = (list: string[]) =>
    list.length ? list.join(', ') : <span className="pill neutral">{t.invUnused}</span>;
  const shown = <T extends { usedBy: string[] }>(list: T[]) =>
    unusedOnly ? list.filter((x) => !x.usedBy.length) : list;
  const day = (v?: string) => {
    const d = new Date(v || '');
    return isNaN(d.getTime()) || d.getFullYear() < 2000
      ? '—'
      : d.toLocaleDateString(lang === 'es' ? 'es-419' : 'en');
  };
  const empty = (n: number, columns: number) =>
    n === 0 && (
      <tr>
        <td colSpan={columns} className="muted">
          {t.invNone}
        </td>
      </tr>
    );
  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.inventory}</h1>
          <p>{t.invSub}</p>
        </div>
        <div className="action-row">
          <select
            aria-label={t.servers}
            value={selected}
            onChange={(e) => onSelect(e.target.value)}
          >
            {servers.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
          <button
            className="secondary"
            disabled={!selected || (!data && !error)}
            onClick={() => setRound((n) => n + 1)}
          >
            ↻ {t.refresh}
          </button>
        </div>
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {note && (
        <div className="success" role="status">
          {note}
        </div>
      )}
      {!data && !error && <div className="empty">{selected ? t.loading : t.selectServer}</div>}
      {data && sum && (
        <section className="panel">
          <div className="panel-head">
            <div className="tabs" role="tablist" aria-label={t.inventory}>
              {(
                [
                  ['containers', t.rsContainers, containers.length],
                  ['images', t.invImages, data.images.length],
                  ['volumes', t.invVolumes, data.volumes.length],
                  ['networks', t.invNetworks, data.networks.length],
                ] as const
              ).map(([id, label, count]) => (
                <button
                  key={id}
                  role="tab"
                  aria-selected={tab === id}
                  className={'small ' + (tab === id ? 'active' : '')}
                  onClick={() => setTab(id)}
                >
                  {label} <span className="count">{count}</span>
                </button>
              ))}
            </div>
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={unusedOnly}
                onChange={(e) => setUnusedOnly(e.target.checked)}
              />
              {t.invOnlyUnused}
            </label>
          </div>
          <div className="inventory-note muted tiny">
            {!control && !demo && <p>{t.rsNeedsControl}</p>}
            {tab === 'containers' && <p>{t.rsContainersHelp}</p>}
            {tab === 'images' && (
              <p>
                {formatBytes(sum.imageBytes)} · {formatBytes(sum.unusedImageBytes)}{' '}
                {t.invUnusedBytes}. {t.invShared}{' '}
                {allowed && marked.length > 0 && (
                  <button
                    className="small"
                    onClick={() =>
                      open({
                        title: t.rsRemoveUnused,
                        target: data.images
                          .filter((i) => marked.includes(i.id))
                          .map((i) => i.tags[0] || i.id.slice(7, 19))
                          .join(', '),
                        help: t.rsRemoveUnusedHelp,
                        changes: marked.map((id) => ({ kind: 'image', action: 'remove', id })),
                      })
                    }
                  >
                    {t.rsRemoveUnused} ({marked.length})
                  </button>
                )}
              </p>
            )}
            {tab === 'volumes' && (
              <p>
                {t.invVolumeWarning}{' '}
                {sizes ? (
                  <b>
                    {t.invTotal} {formatBytes(sum.volumeBytes)}
                  </b>
                ) : (
                  !demo && (
                    <button className="small" disabled={measuring} onClick={measure}>
                      {measuring ? t.invMeasuring : t.invMeasure}
                    </button>
                  )
                )}
              </p>
            )}
            {tab === 'networks' && <p>{t.invNetworkHelp}</p>}
            {allowed && (tab === 'volumes' || tab === 'networks') && (
              <button
                className="small"
                onClick={() =>
                  open({
                    title: tab === 'volumes' ? t.rsNewVolume : t.rsNewNetwork,
                    target: '',
                    help: '',
                    changes: [],
                    create: tab === 'volumes' ? 'volume' : 'network',
                  })
                }
              >
                + {tab === 'volumes' ? t.rsNewVolume : t.rsNewNetwork}
              </button>
            )}
          </div>
          <div className="table-scroll" role="tabpanel">
            {tab === 'containers' && (
              <table>
                <thead>
                  <tr>
                    <th>{t.name}</th>
                    <th>{t.image}</th>
                    <th>{t.state}</th>
                    <th>{t.rsActions}</th>
                  </tr>
                </thead>
                <tbody>
                  {containers
                    .filter((c) => !unusedOnly || c.state !== 'running')
                    .map((c) => (
                      <tr key={c.id}>
                        <td>{c.name}</td>
                        <td>{c.image}</td>
                        <td>{c.status}</td>
                        <td>
                          {(['pause', 'unpause'] as const)
                            .filter((a) => canAction(a, c.state))
                            .map((a) => (
                              <button
                                key={a}
                                className="small"
                                disabled={busy || !control}
                                onClick={() => onAction(c, a)}
                              >
                                {t[a]}
                              </button>
                            ))}
                          {allowed &&
                            ['exited', 'created', 'dead'].includes(c.state) &&
                            remove('container', c.id, c.name, t.rsContainerHelp, true)}
                        </td>
                      </tr>
                    ))}
                  {empty(containers.length, 4)}
                </tbody>
              </table>
            )}
            {tab === 'images' && (
              <table>
                <thead>
                  <tr>
                    {allowed && (
                      <th>
                        <input
                          type="checkbox"
                          aria-label={t.rsPickAll}
                          checked={marked.length > 0}
                          onChange={() =>
                            setMarked(
                              marked.length
                                ? []
                                : data.images.filter((i) => !i.usedBy.length).map((i) => i.id),
                            )
                          }
                        />
                      </th>
                    )}
                    <th>{t.image}</th>
                    <th>{t.invSize}</th>
                    <th>{t.invCreated}</th>
                    <th>{t.invUsedBy}</th>
                  </tr>
                </thead>
                <tbody>
                  {shown(data.images).map((i) => (
                    <tr key={i.id}>
                      {allowed && (
                        <td>
                          {!i.usedBy.length && (
                            <input
                              type="checkbox"
                              aria-label={i.tags[0] || i.id.slice(7, 19)}
                              checked={marked.includes(i.id)}
                              onChange={(e) =>
                                setMarked(
                                  e.target.checked
                                    ? [...marked, i.id]
                                    : marked.filter((x) => x !== i.id),
                                )
                              }
                            />
                          )}
                        </td>
                      )}
                      <td>
                        {i.tags.length ? (
                          i.tags.map((tag) => <div key={tag}>{tag}</div>)
                        ) : (
                          <span className="muted">{t.invUntagged}</span>
                        )}
                        <small className="mono muted">
                          {i.id.replace('sha256:', '').slice(0, 12)}
                        </small>
                      </td>
                      <td className="usage">{formatBytes(i.size)}</td>
                      <td>{day(i.createdAt)}</td>
                      <td>{users(i.usedBy)}</td>
                    </tr>
                  ))}
                  {empty(shown(data.images).length, 5)}
                </tbody>
              </table>
            )}
            {tab === 'volumes' && (
              <table>
                <thead>
                  <tr>
                    <th>{t.name}</th>
                    <th>{t.invSize}</th>
                    <th>{t.invProject}</th>
                    <th>{t.invCreated}</th>
                    <th>{t.invUsedBy}</th>
                  </tr>
                </thead>
                <tbody>
                  {shown(data.volumes).map((v) => (
                    <tr key={v.name}>
                      <td>
                        <div className="mono" title={v.name}>
                          {v.anonymous ? v.name.slice(0, 12) + '…' : v.name}
                        </div>
                        <small className="muted">
                          {v.anonymous ? t.invAnonymous + ' · ' : ''}
                          {v.driver}
                        </small>
                      </td>
                      <td className="usage">
                        {sizes && sizes[v.name] !== undefined ? formatBytes(sizes[v.name]) : '—'}
                      </td>
                      <td>{v.project || '—'}</td>
                      <td>{day(v.createdAt)}</td>
                      <td>
                        {users(v.usedBy)}{' '}
                        {allowed &&
                          !v.usedBy.length &&
                          remove(
                            'volume',
                            v.name,
                            v.name,
                            t.rsVolumeLost +
                              (v.project ? ' ' + t.rsVolumeProject + ' ' + v.project + '.' : ''),
                            true,
                          )}
                      </td>
                    </tr>
                  ))}
                  {empty(shown(data.volumes).length, 5)}
                </tbody>
              </table>
            )}
            {tab === 'networks' && (
              <table>
                <thead>
                  <tr>
                    <th>{t.name}</th>
                    <th>{t.invDriver}</th>
                    <th>{t.invProject}</th>
                    <th>{t.invUsedBy}</th>
                  </tr>
                </thead>
                <tbody>
                  {shown(data.networks).map((n) => (
                    <tr key={n.id}>
                      <td>
                        <div className="mono">{n.name}</div>
                        <small className="muted">
                          {[n.builtIn && t.invBuiltIn, n.internal && t.invInternal]
                            .filter(Boolean)
                            .join(' · ')}
                        </small>
                      </td>
                      <td>{n.driver}</td>
                      <td>{n.project || '—'}</td>
                      <td>
                        {n.builtIn && !n.usedBy.length ? (
                          <span className="muted">—</span>
                        ) : (
                          users(n.usedBy)
                        )}{' '}
                        {allowed && !n.builtIn && (
                          <span className="action-row">
                            <button
                              className="small"
                              onClick={() =>
                                open({
                                  title: t.rsConnect,
                                  target: n.name,
                                  help: t.rsConnectHelp,
                                  changes: [],
                                  connect: n,
                                })
                              }
                            >
                              {t.rsConnect}
                            </button>
                            {n.usedBy.map((c) => (
                              <button
                                key={c}
                                className="small"
                                onClick={() =>
                                  open({
                                    title: t.rsDisconnect,
                                    target: n.name + ' · ' + c,
                                    help: t.rsDisconnectHelp,
                                    type: c,
                                    changes: [
                                      {
                                        kind: 'network',
                                        action: 'disconnect',
                                        id: n.id,
                                        container: c,
                                      },
                                    ],
                                  })
                                }
                              >
                                {t.rsDisconnect} {n.usedBy.length > 1 ? c : ''}
                              </button>
                            ))}
                            {!n.usedBy.length && remove('network', n.id, n.name, t.rsNetworkHelp)}
                          </span>
                        )}
                      </td>
                    </tr>
                  ))}
                  {empty(shown(data.networks).length, 4)}
                </tbody>
              </table>
            )}
          </div>
        </section>
      )}
      {ask && (
        <div className="overlay">
          <section
            className="modal narrow"
            role="dialog"
            aria-modal="true"
            aria-labelledby="resource-title"
          >
            <h2 id="resource-title">{ask.title}</h2>
            {ask.target && <p className="confirm-target">{ask.target}</p>}
            {ask.help && <p className="muted">{ask.help}</p>}
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void send(ask);
              }}
            >
              {ask.type && (
                <label className="permission-field">
                  {t.typeName} <strong className="mono">{ask.type}</strong>
                  <input
                    autoFocus
                    autoComplete="off"
                    spellCheck={false}
                    value={typed}
                    onChange={(e) => setTyped(e.target.value)}
                  />
                </label>
              )}
              {ask.create && (
                <label>
                  {t.name}
                  <input
                    autoFocus
                    required
                    pattern="[a-zA-Z0-9][a-zA-Z0-9_.\-]{0,127}"
                    spellCheck={false}
                    value={typed}
                    onChange={(e) => setTyped(e.target.value)}
                  />
                </label>
              )}
              {ask.create === 'network' && (
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={internal}
                    onChange={(e) => setInternal(e.target.checked)}
                  />
                  <span>{t.rsInternal}</span>
                </label>
              )}
              {ask.connect && (
                <label>
                  {t.rsWhich}
                  <select required value={typed} onChange={(e) => setTyped(e.target.value)}>
                    <option value="" />
                    {containers
                      .filter((c) => !ask.connect!.usedBy.includes(c.name))
                      .map((c) => (
                        <option key={c.id}>{c.name}</option>
                      ))}
                  </select>
                </label>
              )}
              {failure && (
                <div className="alert" role="alert">
                  {failure}
                </div>
              )}
              <div className="modal-footer">
                <button
                  type="button"
                  className="secondary"
                  disabled={sending}
                  onClick={() => setAsk(null)}
                >
                  {t.cancel}
                </button>
                <button
                  className="primary"
                  disabled={
                    sending ||
                    (!!ask.type && typed !== ask.type) ||
                    ((!!ask.create || !!ask.connect) && !typed.trim())
                  }
                >
                  {sending ? t.loading : ask.create ? t.rsCreate : ask.title}
                </button>
              </div>
            </form>
          </section>
        </div>
      )}
    </>
  );
}
