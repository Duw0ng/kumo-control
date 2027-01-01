import { useCallback, useEffect, useState } from 'react';
import type { Backup, BackupList, Container, Server } from './types';
import { api } from './api';
import { describeCode, formatApiError } from './api-errors';
import { AskDialog } from './AskDialog';
import { DatabaseDialog } from './DatabaseDialog';
import { DestinationPanel } from './DestinationPanel';
import { FolderBackups } from './FolderBackups';
import { backupFile, newest, restoreCommand } from './backups';
import { formatBytes } from './usage';
import { copy, type Language } from './i18n';

type Ask =
  | { kind: 'enable' }
  | { kind: 'disable' }
  | { kind: 'restore'; backup: Backup }
  | { kind: 'putback'; backup: Backup }
  | { kind: 'delete'; backup: Backup }
  | { kind: 'export' }
  | { kind: 'import' };

export function BackupsPage({
  servers,
  selected,
  onSelect,
  onServer,
  onImported,
  demo,
  admin,
  lang,
}: {
  servers: Server[];
  selected: string;
  onSelect: (id: string) => void;
  onServer: (id: string, backup: boolean) => void;
  onImported: () => void;
  demo: boolean;
  admin: boolean;
  lang: Language;
}) {
  const t = copy[lang];
  const server = servers.find((s) => s.id === selected);
  const [data, setData] = useState<BackupList | null>(null);
  const [containers, setContainers] = useState<Container[] | null>(null);
  const databases = containers?.filter((c) => c.engine);
  const [replace, setReplace] = useState(false);
  const [typed, setTyped] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  const [ask, setAsk] = useState<Ask | null>(null);
  const [looking, setLooking] = useState<Container | null>(null);
  const close = useCallback(() => setAsk(null), []);
  const restore = data?.restore;
  const running =
    !!data?.testing ||
    !!data?.backups.some((b) => b.status === 'running') ||
    restore?.status === 'running';

  const load = useCallback(
    () =>
      api
        .backups()
        .then(setData)
        .catch((e) => setError(formatApiError(e, lang))),
    [lang],
  );
  useEffect(() => {
    if (demo) return;
    void load();
    const timer = setInterval(() => !document.hidden && void load(), running ? 2000 : 20000);
    return () => clearInterval(timer);
  }, [demo, load, running]);
  useEffect(() => {
    setContainers(null);
    setError('');
    if (demo || !selected) return;
    const stop = new AbortController();
    api
      .snapshot(selected, stop.signal)
      .then((s) => {
        if (!s.dockerAvailable) throw new Error(describeCode(s.dockerErrorCode || '', lang));
        setContainers(s.containers);
      })
      .catch((e) => {
        if (!stop.signal.aborted) setError(formatApiError(e, lang));
      });
    return () => stop.abort();
  }, [selected, demo, lang]);

  // Returns the text of the failure, '' when it worked. The work may return the
  // message to show.
  const act = async (work: () => Promise<unknown>, done = '') => {
    setBusy(true);
    setNotice('');
    setError('');
    try {
      const said = await work();
      await load();
      setNotice(typeof said === 'string' ? said : done);
      return '';
    } catch (e) {
      return formatApiError(e, lang);
    } finally {
      setBusy(false);
    }
  };
  const inPage = async (work: () => Promise<unknown>, done = '') => setError(await act(work, done));
  const inDialog = async (work: () => Promise<unknown>, done = '') => {
    const failure = await act(work, done);
    if (!failure) setAsk(null);
    return failure;
  };
  const head = (
    <div className="page-head">
      <div>
        <h1>{t.backups}</h1>
        <p>{t.bkSub}</p>
      </div>
      {!demo && (
        <select aria-label={t.servers} value={selected} onChange={(e) => onSelect(e.target.value)}>
          {servers.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>
      )}
    </div>
  );
  if (demo)
    return (
      <>
        {head}
        <div className="empty">{t.notInDemo}</div>
      </>
    );

  const locale = lang === 'es' ? 'es-419' : 'en-GB';
  const when = (v?: string) =>
    v ? new Date(v).toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' }) : '—';
  const state = (b: Backup) =>
    b.status === 'ok' ? (
      <>
        <span className="pill ok">✓ {t.bkOk}</span>
        {data?.testing === b.id ? (
          <small className="muted block">{t.rtRunning}…</small>
        ) : (
          b.tested && (
            <small
              className={'block ' + (b.tested.error === 'test_broken' ? 'bad-text' : 'muted')}
              title={when(b.tested.at)}
            >
              {!b.tested.error
                ? '✓ ' +
                  t.rtOk +
                  (b.engine === 'files'
                    ? `: ${b.tested.files || 0} ${t.rtFiles}`
                    : b.engine === 'redis'
                      ? `: ${b.tested.keys || 0} ${t.rtKeys}`
                      : `: ${b.tested.tables || 0} ${t.rtTables}`)
                : (['test_broken', 'backup_unverified'].includes(b.tested.error)
                    ? '✗ ' + t.rtBad
                    : t.rtNot) +
                  ': ' +
                  describeCode(b.tested.error, lang)}
            </small>
          )
        )}
      </>
    ) : b.status === 'running' ? (
      <span className="pill neutral">{t.bkRunning}</span>
    ) : (
      <>
        <span className="pill bad">{t.bkFailed}</span>
        <small className="muted block">{describeCode(b.error || '', lang)}</small>
      </>
    );
  return (
    <>
      {head}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {notice && (
        <div className="success" role="status">
          {notice}
        </div>
      )}
      {data && !data.available && <div className="alert">{t.bkUnavailable}</div>}
      <section className="panel" aria-label={t.bkDatabases}>
        <div className="panel-head">
          <div>
            <h2>{t.bkDatabases}</h2>
            <p className="muted tiny">{server?.backup ? t.bkOn : t.bkOff}</p>
          </div>
          {server && admin && (
            <button
              className={server.backup ? 'secondary' : 'primary'}
              disabled={busy}
              onClick={() => setAsk({ kind: server.backup ? 'disable' : 'enable' })}
            >
              {server.backup ? t.bkDisable : t.bkEnable}
            </button>
          )}
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>{t.name}</th>
                <th>{t.bkLast}</th>
                <th>{t.bkDaily}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {databases?.map((c) => {
                const last = newest(data?.backups || [], selected, c.name);
                const plan = data?.plans.find(
                  (p) => !p.files && p.serverId === selected && p.container === c.name,
                );
                const off = busy || !server?.backup || !data?.available;
                return (
                  <tr key={c.id}>
                    <td>
                      <b>{c.name}</b>
                      <small className="muted block">{c.image}</small>
                    </td>
                    <td>{last ? when(last.startedAt) : t.bkNever}</td>
                    <td>
                      <select
                        aria-label={t.bkDaily + ' · ' + c.name}
                        value={plan?.keep || 0}
                        disabled={off}
                        onChange={(e) =>
                          inPage(() => api.backupPlan(selected, c.name, Number(e.target.value)))
                        }
                      >
                        <option value={0}>{t.bkNoPlan}</option>
                        {[...new Set([3, 7, 14, 30, ...(plan ? [plan.keep] : [])])]
                          .sort((a, b) => a - b)
                          .map((n) => (
                            <option key={n} value={n}>
                              {t.bkKeep} {n}
                            </option>
                          ))}
                      </select>
                      {plan && (
                        <small className="muted block">
                          {t.bkNext} {when(plan.nextAt)}
                        </small>
                      )}
                    </td>
                    <td className="right">
                      <button
                        className="secondary small"
                        disabled={!server?.backup || c.state !== 'running'}
                        onClick={() => setLooking(c)}
                      >
                        {t.dbStatus}
                      </button>{' '}
                      <button
                        className="secondary small"
                        disabled={off || running || c.state !== 'running'}
                        onClick={() => inPage(() => api.startBackup(selected, c.name))}
                      >
                        {t.bkNow}
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          {databases && !databases.length && <p className="muted jobs-empty">{t.bkNoDatabases}</p>}
          {!databases && !error && <p className="muted jobs-empty">{t.loading}</p>}
        </div>
      </section>
      {server && (
        <FolderBackups
          server={server}
          containers={containers}
          data={data}
          running={running}
          when={when}
          onDone={load}
          lang={lang}
        />
      )}
      {restore && (
        <div
          className={
            restore.status === 'failed'
              ? 'alert'
              : restore.status === 'ok'
                ? 'success'
                : 'alert calm'
          }
          role="status"
        >
          {restore.status === 'running' ? (
            <>
              <span>
                {t.flRestoring} {formatBytes(restore.bytes)}
              </span>
              <button className="secondary small" onClick={() => inPage(() => api.cancelBackup())}>
                {t.cancel}
              </button>
            </>
          ) : restore.status === 'ok' ? (
            <span>
              {restore.aside ? t.flRestoredAside : t.flRestored}{' '}
              {restore.aside && <span className="mono">{restore.aside}</span>}
            </span>
          ) : (
            <span>
              {t.flRestoreFailed} {describeCode(restore.error || '', lang)}
            </span>
          )}
        </div>
      )}
      {data?.available && admin && (
        <section className="panel" aria-label={t.rtTitle}>
          <div className="panel-head">
            <div>
              <h2>
                {t.rtTitle} {data.autoTests && <span className="pill green">{t.rtOn}</span>}
              </h2>
              <p className="muted tiny">
                {t.rtHelp} {t.rtNeeds}
              </p>
            </div>
            <label className="checkbox-row">
              <input
                type="checkbox"
                checked={data.autoTests}
                disabled={busy}
                onChange={(e) => {
                  const on = e.target.checked;
                  void inPage(() => api.backupTests(on));
                }}
              />
              <span>{t.rtWeekly}</span>
            </label>
          </div>
        </section>
      )}
      {data && <DestinationPanel data={data} admin={admin} act={act} lang={lang} />}
      <section className="panel" aria-label={t.bkCopies}>
        <div className="panel-head">
          <div>
            <h2>
              {t.bkCopies}{' '}
              <span className="count">
                {data?.backups.filter((b) => b.status === 'ok').length || 0}
              </span>
            </h2>
            <p className="muted tiny">
              {t.bkCopiesHelp} {data?.folder && <code>{data.folder}</code>}
            </p>
          </div>
        </div>
        <div className="table-scroll">
          <table>
            <thead>
              <tr>
                <th>{t.bkDate}</th>
                <th>{t.name}</th>
                <th>{t.state}</th>
                <th>{t.bkSize}</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {data?.backups.map((b) => (
                <tr key={b.id}>
                  <td>
                    {when(b.startedAt)}
                    <small className="muted block">{b.scheduled ? t.bkAuto : t.bkManual}</small>
                  </td>
                  <td>
                    <b>{b.container}</b>
                    <small className="muted block">{b.serverName}</small>
                    {b.paths?.map((p) => (
                      <small className="muted block mono" key={p}>
                        {p}
                      </small>
                    ))}
                  </td>
                  <td>{state(b)}</td>
                  <td>
                    {b.status === 'running' && formatBytes(b.dumpSize)}
                    {b.status === 'ok' && (
                      <>
                        {formatBytes(b.size)}
                        <small className="muted block">
                          {b.engine === 'files'
                            ? t.flUnpacked
                            : b.engine === 'redis'
                              ? 'RDB'
                              : 'SQL'}
                          : {formatBytes(b.dumpSize)}
                        </small>
                        {b.offsite && <small className="muted block">✓ {t.dsBoth}</small>}
                      </>
                    )}
                  </td>
                  <td className="right">
                    <div className="action-row">
                      {b.status === 'ok' && (
                        <>
                          <a
                            className="button secondary small"
                            href={api.backupUrl(b.id)}
                            download={backupFile(b)}
                          >
                            {t.bkDownload}
                          </a>
                          <button
                            className="secondary small"
                            disabled={b.engine === 'files' && running}
                            onClick={() => {
                              setReplace(false);
                              setTyped('');
                              setAsk({
                                kind: b.engine === 'files' ? 'putback' : 'restore',
                                backup: b,
                              });
                            }}
                          >
                            {b.engine === 'files' ? t.flPutBack : t.bkRestore}
                          </button>
                        </>
                      )}
                      {b.status === 'ok' && (
                        <button
                          className="secondary small"
                          disabled={busy || running}
                          onClick={() => inPage(() => api.testBackup(b.id))}
                        >
                          {t.rtTest}
                        </button>
                      )}
                      {(b.status === 'running' || data.testing === b.id) && (
                        <button
                          className="secondary small"
                          onClick={() => inPage(() => api.cancelBackup())}
                        >
                          {t.cancel}
                        </button>
                      )}
                      {b.status !== 'running' && (
                        <button
                          className="secondary small"
                          disabled={busy}
                          onClick={() => setAsk({ kind: 'delete', backup: b })}
                        >
                          {t.bkDelete}
                        </button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {data && !data.backups.length && <p className="muted jobs-empty">{t.bkNone}</p>}
        </div>
      </section>
      {admin && (
        <section className="panel" aria-label={t.cfgTitle}>
          <div className="panel-head">
            <div>
              <h2>{t.cfgTitle}</h2>
              <p className="muted tiny">{t.cfgHelp}</p>
            </div>
            <div className="action-row">
              <button className="secondary" onClick={() => setAsk({ kind: 'export' })}>
                {t.cfgExport}
              </button>
              <button className="secondary" onClick={() => setAsk({ kind: 'import' })}>
                {t.cfgImport}
              </button>
            </div>
          </div>
        </section>
      )}
      {looking && server && (
        <DatabaseDialog
          server={server.id}
          control={server.control && (!server.level || server.level === 'manage')}
          container={looking}
          lang={lang}
          onClose={() => setLooking(null)}
        />
      )}
      {ask?.kind === 'enable' && server && (
        <AskDialog
          title={t.bkEnable}
          action={t.bkEnable}
          lang={lang}
          onClose={close}
          fields={[
            {
              name: 'password',
              label: t.password,
              type: 'password',
              complete: 'current-password',
            },
          ]}
          run={(v) =>
            inDialog(async () => {
              await api.backupPermission(server.id, true, v.password);
              onServer(server.id, true);
            })
          }
        >
          <p>
            <b>{server.name}</b>
          </p>
          <p>{t.bkEnableHelp}</p>
        </AskDialog>
      )}
      {ask?.kind === 'disable' && server && (
        <AskDialog
          title={t.bkDisable}
          action={t.bkDisable}
          lang={lang}
          onClose={close}
          run={() =>
            inDialog(async () => {
              await api.backupPermission(server.id, false);
              onServer(server.id, false);
            })
          }
        >
          <p>{t.bkDisableHelp}</p>
        </AskDialog>
      )}
      {ask?.kind === 'delete' && (
        <AskDialog
          title={t.bkDelete}
          action={t.bkDelete}
          lang={lang}
          onClose={close}
          run={() => inDialog(() => api.deleteBackup(ask.backup.id))}
        >
          <p>
            <b>{ask.backup.container}</b> · {when(ask.backup.startedAt)}
          </p>
          <p>
            {t.bkDeleteHelp} {ask.backup.offsite && t.dsDelete}
          </p>
        </AskDialog>
      )}
      {ask?.kind === 'restore' && (
        <AskDialog title={t.bkRestore} lang={lang} onClose={close}>
          <p className="warning-box">⚠ {t.bkRestoreRisk}</p>
          <ol className="steps">
            <li>{t.bkStep1}</li>
            <li>{t.bkStep2}</li>
            <li>{t.bkStep3}</li>
          </ol>
          <pre className="command" tabIndex={0}>
            {restoreCommand(ask.backup)}
          </pre>
          <p className="muted tiny">
            {ask.backup.engine === 'postgres'
              ? t.bkRolesNote
              : ask.backup.engine === 'redis'
                ? t.bkRedisNote
                : t.bkMysqlNote}
          </p>
        </AskDialog>
      )}
      {ask?.kind === 'putback' && (
        <AskDialog
          title={t.flPutBack}
          action={t.flPutBack}
          lang={lang}
          onClose={close}
          fields={[
            {
              name: 'password',
              label: t.password,
              type: 'password',
              complete: 'current-password',
            },
          ]}
          run={(v) =>
            inDialog(() => api.restoreBackup(ask.backup.id, replace, typed, v.password || ''))
          }
        >
          <p>
            <b>{ask.backup.container}</b> · {when(ask.backup.startedAt)}
          </p>
          <label className="checkbox-row">
            <input type="radio" name="how" checked={!replace} onChange={() => setReplace(false)} />
            <span>
              <b>{t.flAside}</b>
              <small className="muted block">{t.flAsideHelp}</small>
            </span>
          </label>
          <label className="checkbox-row">
            <input type="radio" name="how" checked={replace} onChange={() => setReplace(true)} />
            <span>
              <b>{t.flReplace}</b>
              <small className="muted block">{t.flReplaceHelp}</small>
            </span>
          </label>
          {replace && (
            <label>
              {t.flTypeName} <strong className="mono">{ask.backup.container}</strong>
              <input
                required
                autoComplete="off"
                spellCheck={false}
                value={typed}
                onChange={(e) => setTyped(e.target.value)}
              />
            </label>
          )}
        </AskDialog>
      )}
      {ask?.kind === 'export' && (
        <AskDialog
          title={t.cfgExport}
          action={t.cfgExport}
          lang={lang}
          onClose={close}
          fields={[
            {
              name: 'password',
              label: t.password,
              type: 'password',
              complete: 'current-password',
            },
            {
              name: 'passphrase',
              label: t.cfgPassphrase,
              type: 'password',
              complete: 'new-password',
              minLength: 12,
            },
            { name: 'again', label: t.cfgAgain, type: 'password', complete: 'new-password' },
          ]}
          run={async (v) =>
            v.passphrase !== v.again
              ? t.cfgDifferent
              : inDialog(() => api.exportConfig(v.password, v.passphrase), t.cfgExported)
          }
        >
          <p>{t.cfgExportHelp}</p>
        </AskDialog>
      )}
      {ask?.kind === 'import' && (
        <AskDialog
          title={t.cfgImport}
          action={t.cfgImport}
          lang={lang}
          onClose={close}
          fields={[
            { name: 'file', label: t.cfgFile, type: 'file' },
            { name: 'passphrase', label: t.cfgPassphrase, type: 'password' },
            {
              name: 'password',
              label: t.password,
              type: 'password',
              complete: 'current-password',
            },
          ]}
          run={(v, file) =>
            inDialog(async () => {
              if (!file) return '';
              const r = await api.importConfig(file, v.password, v.passphrase);
              onImported();
              return `${t.cfgAdded} ${r.added}. ${t.cfgSkipped} ${r.skipped}.`;
            })
          }
        >
          <p>{t.cfgImportHelp}</p>
        </AskDialog>
      )}
    </>
  );
}
