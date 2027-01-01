import { useEffect, useState } from 'react';
import type { Cloud, Firewall, FirewallRule, Server, SystemInfo } from './types';
import { api } from './api';
import { ApiError, formatApiError } from './api-errors';
import { cloudLets, onlyCloud, twin } from './firewall';
import { EnableFirewall } from './EnableFirewall';
import { OracleDialog } from './OracleDialog';
import { copy, type Language } from './i18n';

export function FirewallPanel({
  server,
  ports,
  admin,
  lang,
}: {
  server: Server;
  ports: SystemInfo['ports'];
  admin: boolean;
  lang: Language;
}) {
  const t = copy[lang];
  const [data, setData] = useState<Firewall | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [cloud, setCloud] = useState<Cloud | null>(null);
  const [cloudError, setCloudError] = useState('');
  const [elsewhere, setElsewhere] = useState(false);
  const [forgetting, setForgetting] = useState(false);
  const [connecting, setConnecting] = useState(false);
  const [round, setRound] = useState(0);
  const [asked, setAsked] = useState<FirewallRule | null>(null);
  const [port, setPort] = useState('');
  const [proto, setProto] = useState('tcp');
  const [from, setFrom] = useState('');
  useEffect(() => {
    let active = true;
    setCloudError('');
    setElsewhere(false);
    setForgetting(false);
    api
      .cloud(server.id)
      .then((c) => active && setCloud(c))
      .catch((e) => {
        if (!active) return;
        setCloud({ provider: 'oracle', rules: [] });
        setElsewhere(e instanceof ApiError && e.code === 'oracle_not_here');
        setCloudError(formatApiError(e, lang));
      });
    return () => {
      active = false;
    };
  }, [server.id, round, lang]);
  useEffect(() => {
    if (!server.terminal) return;
    let active = true;
    api
      .firewall(server.id)
      .then((f) => active && setData(f))
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [server.id, server.terminal, lang]);
  if (!server.terminal) return <p className="muted jobs-empty">{t.fwPermission}</p>;
  // A server that is not on Oracle does not mean that the account is wrong.
  const keeps = !!cloud?.provider && (!cloudError || elsewhere);
  const linked = !!cloud?.provider && !cloudError;
  // First the server, then the provider: each one tells how it went.
  const act = async (
    here: (() => Promise<Firewall>) | null,
    there: (() => Promise<Cloud>) | null,
  ) => {
    setBusy(true);
    setError('');
    setAsked(null);
    let done = false;
    try {
      if (here) setData(await here());
      done = true;
      if (there) setCloud(await there());
      return true;
    } catch (e) {
      setError((done && here ? t.orFailed + ' ' : '') + formatApiError(e, lang));
      return done;
    } finally {
      setBusy(false);
    }
  };
  const can = data?.kind === 'ufw' || data?.kind === 'iptables';
  return (
    <div className="firewall">
      {connecting && (
        <OracleDialog
          lang={lang}
          onClose={() => setConnecting(false)}
          onDone={() => {
            setConnecting(false);
            setRound((n) => n + 1);
          }}
        />
      )}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {!data && !error && <p className="muted jobs-empty">{t.loading}</p>}
      {data && (
        <>
          <p className="monitor-note">
            {data.kind === 'none' ? (
              t.fwNone
            ) : data.kind === 'firewalld' || data.kind === 'unknown' ? (
              t.fwOther
            ) : (
              <>
                <b>{data.kind}</b> · {data.default === 'deny' ? t.fwDeny : t.fwAllow}
              </>
            )}
          </p>
          <p className="muted tiny monitor-note">{t.fwHelp}</p>
          {cloud && (
            <div className="monitor-note oracle">
              <span className={cloudError && !elsewhere ? 'alert' : 'muted tiny'}>
                {cloudError ? 'Oracle: ' + cloudError : cloud.provider ? '✓ ' + t.orOn : t.orOff}
              </span>
              {admin && (
                <button
                  className="secondary small"
                  disabled={busy}
                  onClick={() => {
                    if (!keeps) return setConnecting(true);
                    if (!forgetting) return setForgetting(true);
                    api
                      .setOracle('')
                      .then(() => setRound((n) => n + 1))
                      .catch((e) => setError(formatApiError(e, lang)));
                  }}
                >
                  {!keeps ? t.orConnect : forgetting ? t.orForgetSure : t.orForget}
                </button>
              )}
              {cloudError && (
                <button className="secondary small" onClick={() => setRound((n) => n + 1)}>
                  ↻ {t.refresh}
                </button>
              )}
            </div>
          )}
          {data.canEnable && (
            <EnableFirewall
              server={server}
              ssh={data.ssh}
              ports={ports}
              lang={lang}
              onDone={setData}
            />
          )}
          {can && !data.saved && <p className="warning-box monitor-note">⚠ {t.fwUnsaved}</p>}
          {(can || linked) && (
            <form
              className="filters monitor-note"
              onSubmit={(e) => {
                e.preventDefault();
                const open = { port: port.trim().replace('-', ':'), proto, from: from.trim() };
                void act(
                  can ? () => api.changeFirewall(server.id, { open }) : null,
                  linked ? () => api.changeCloud(server.id, { open }) : null,
                ).then((ok) => ok && setPort(''));
              }}
            >
              <input
                required
                aria-label={t.sysPort}
                placeholder={t.fwPort}
                value={port}
                onChange={(e) => setPort(e.target.value)}
              />
              <select
                aria-label={t.fwProto}
                value={proto}
                onChange={(e) => setProto(e.target.value)}
              >
                <option value="tcp">TCP</option>
                <option value="udp">UDP</option>
              </select>
              <input
                aria-label={t.fwFrom}
                placeholder={t.fwFrom}
                value={from}
                onChange={(e) => setFrom(e.target.value)}
              />
              <button className="primary" disabled={busy || !server.control}>
                {busy ? t.loading : t.fwOpen}
              </button>
            </form>
          )}
          {!server.control && <p className="muted tiny monitor-note">{t.svControl}</p>}
          {asked && (
            <div className="warning-box monitor-note" role="alertdialog" aria-label={t.fwClose}>
              <p>
                {t.fwCloseRisk}{' '}
                <b>
                  {asked.port}/{asked.proto || 'tcp+udp'}
                </b>
              </p>
              <div className="action-row">
                <button className="secondary small" onClick={() => setAsked(null)}>
                  {t.cancel}
                </button>
                <button
                  className="primary small"
                  onClick={() => {
                    const other = linked ? twin(cloud.rules, asked) : undefined;
                    void act(
                      () => api.changeFirewall(server.id, { close: asked.text, v6: asked.v6 }),
                      other ? () => api.changeCloud(server.id, { close: other.id! }) : null,
                    );
                  }}
                >
                  {t.confirm}
                </button>
              </div>
            </div>
          )}
          <div className="table-scroll">
            <table>
              <thead>
                <tr>
                  <th>{t.sysPort}</th>
                  <th>{t.sysScope}</th>
                  <th>{t.state}</th>
                  {linked && <th>{t.orState}</th>}
                  <th></th>
                </tr>
              </thead>
              <tbody>
                {data.rules.map((r, i) => (
                  <tr key={i + r.text}>
                    <td>
                      <b>{r.port ? `${r.port}/${r.proto || 'tcp+udp'}` : t.fwAll}</b>
                      <small className="muted block mono">{r.text}</small>
                    </td>
                    <td>
                      {r.from || t.fwAnywhere} {r.v6 && <span className="pill neutral">IPv6</span>}
                    </td>
                    <td>
                      <span
                        className={
                          'pill ' +
                          (r.action === 'allow' ? 'ok' : r.action === 'deny' ? 'bad' : 'neutral')
                        }
                      >
                        {r.action === 'allow'
                          ? t.fwLets
                          : r.action === 'deny'
                            ? t.fwStops
                            : t.fwSpecial}
                      </span>
                    </td>
                    {linked && (
                      <td>
                        {r.action !== 'allow' || !r.port ? (
                          ''
                        ) : cloudLets(cloud.rules, r) ? (
                          <span className="pill ok">{t.orOpen}</span>
                        ) : (
                          <>
                            <span className="pill bad">{t.orClosed}</span>{' '}
                            {(r.proto === 'tcp' || r.proto === 'udp') && !r.v6 && (
                              <button
                                className="secondary small"
                                disabled={busy || !server.control}
                                onClick={() =>
                                  void act(null, () =>
                                    api.changeCloud(server.id, {
                                      open: { port: r.port, proto: r.proto, from: r.from },
                                    }),
                                  )
                                }
                              >
                                {t.orAlso}
                              </button>
                            )}
                          </>
                        )}
                      </td>
                    )}
                    <td className="right">
                      {!r.fixed && (
                        <button
                          className="secondary small"
                          disabled={busy || !server.control}
                          onClick={() => setAsked(r)}
                        >
                          {t.fwClose}
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!data.rules.length && <p className="muted jobs-empty">{t.sysNone}</p>}
          </div>
          {linked && onlyCloud(cloud.rules, data.rules).length > 0 && (
            <>
              <h3 className="monitor-note">{t.orOnly}</h3>
              <p className="muted tiny monitor-note">{t.orOnlyHelp}</p>
              <ul className="plain-list monitor-note">
                {onlyCloud(cloud.rules, data.rules).map((c, i) => (
                  <li key={(c.id || '') + i}>
                    <span>
                      <b>{c.port ? `${c.port}/${c.proto || 'tcp+udp'}` : t.fwAll}</b>{' '}
                      <span className="muted">{c.from || t.fwAnywhere}</span>
                    </span>
                    {c.id ? (
                      <button
                        className="secondary small"
                        disabled={busy || !server.control}
                        onClick={() =>
                          void act(null, () => api.changeCloud(server.id, { close: c.id! }))
                        }
                      >
                        {t.fwClose}
                      </button>
                    ) : (
                      <span className="muted tiny">{t.orTheirs}</span>
                    )}
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
    </div>
  );
}
