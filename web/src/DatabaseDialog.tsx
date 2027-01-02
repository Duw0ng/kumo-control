import { useEffect, useState } from 'react';
import type { Container, DatabaseStatus } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { AskDialog } from './AskDialog';
import { DropDatabase, type Doomed } from './DropDatabase';
import { NewDatabase } from './NewDatabase';
import { ago, coreDatabase } from './system';
import { formatBytes } from './usage';
import { copy, type Language } from './i18n';

export function DatabaseDialog({
  server,
  control,
  container,
  lang,
  onClose,
}: {
  server: string;
  control: boolean;
  container: Container;
  lang: Language;
  onClose: () => void;
}) {
  const t = copy[lang];
  const [data, setData] = useState<DatabaseStatus | null>(null);
  const [error, setError] = useState('');
  const [round, setRound] = useState(0);
  const [doomed, setDoomed] = useState<Doomed | null>(null);
  const [said, setSaid] = useState('');
  useEffect(() => {
    let active = true;
    api
      .databaseStatus(server, container.id)
      .then((d) => active && setData(d))
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [server, container.id, round, lang]);
  const redis = data?.engine === 'redis';
  const dropper = (target: Doomed) => (
    <button
      type="button"
      className="secondary small"
      aria-label={t.ddDelete + ' ' + (target.database || target.user)}
      onClick={() => {
        setSaid('');
        setDoomed(target);
      }}
    >
      {t.ddDelete}
    </button>
  );
  const drops = control && !redis;
  const question = doomed && (
    <DropDatabase
      key={JSON.stringify(doomed)}
      server={server}
      container={container.id}
      name={container.name}
      target={doomed}
      lang={lang}
      onClose={() => setDoomed(null)}
      onDone={() => {
        setSaid(t.ddDone + ' ' + (doomed.database || doomed.user));
        setDoomed(null);
        setRound((n) => n + 1);
      }}
    />
  );
  const total = data?.databases.reduce((n, d) => n + (d.size || 0), 0) || 0;
  return (
    <AskDialog title={container.name} lang={lang} onClose={onClose}>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {!data && !error && <p className="muted">{t.loading}</p>}
      {data && (
        <div className="database">
          <dl className="facts">
            <dt>{t.sysVersion}</dt>
            <dd>{data.version}</dd>
            <dt>{t.sysAge}</dt>
            <dd>{ago(data.uptime)}</dd>
            <dt>{t.dbConnections}</dt>
            <dd>
              {data.connections}
              {data.limit > 0 && ` / ${data.limit}`}
            </dd>
            <dt>{redis ? t.memory : t.bkSize}</dt>
            <dd>{formatBytes(redis ? data.memory || 0 : total)}</dd>
          </dl>
          {data.limit > 0 && data.connections / data.limit > 0.8 && (
            <p className="warning-box">⚠ {t.dbFull}</p>
          )}
          {!data.persistent && <p className="warning-box">⚠ {t.dbVolatile}</p>}
          <h3>
            {t.dbDatabases} <span className="count">{data.databases.length}</span>
          </h3>
          <ul className="plain-list">
            {data.databases.map((d) => (
              <li key={d.name}>
                <span>
                  <b>{redis ? 'db' + d.name : d.name}</b>
                  {d.owner && <small className="muted block">{d.owner}</small>}
                </span>
                <span>
                  {d.keys != null
                    ? `${d.keys} ${t.dbKeys}`
                    : d.size != null
                      ? formatBytes(d.size)
                      : '—'}{' '}
                  {drops && !coreDatabase(d.name) && dropper({ database: d.name })}
                </span>
              </li>
            ))}
          </ul>
          {doomed?.database && question}
          {!data.databases.length && <p className="muted">{t.sysNone}</p>}
          {data.users.length > 0 && (
            <>
              <h3>
                {t.dbUsers} <span className="count">{data.users.length}</span>
              </h3>
              <ul className="plain-list">
                {data.users.map((u) => (
                  <li key={u.name + '@' + u.host}>
                    <span>
                      <b>{u.name || t.dbAnonymous}</b>
                      {u.host && <span className="muted">@{u.host}</span>}
                    </span>
                    <span>
                      {u.admin && <span className="pill warn">{t.dbAdmin}</span>}{' '}
                      {!u.login && <span className="pill neutral">{t.dbNoLogin}</span>}{' '}
                      {drops &&
                        !u.admin &&
                        !coreDatabase(u.name) &&
                        dropper({ user: u.name, host: u.host })}
                    </span>
                  </li>
                ))}
              </ul>
              {doomed?.user && question}
            </>
          )}
          {said && (
            <div className="success" role="status">
              {said}
            </div>
          )}
          {drops && (
            <NewDatabase
              key={said}
              server={server}
              container={container.id}
              name={container.name}
              data={data}
              lang={lang}
              onChange={() => setRound((n) => n + 1)}
            />
          )}
          <p className="muted tiny">{t.dbHelp}</p>
        </div>
      )}
    </AskDialog>
  );
}
