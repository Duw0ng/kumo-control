import { useEffect, useState } from 'react';
import type { BackupList, Container, Folder, Server } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { AskDialog } from './AskDialog';
import { folderPath, isCrafty, newest, suggestedFolders } from './backups';
import { formatBytes } from './usage';
import { copy, type Language } from './i18n';

// Copies of what programs keep on disk: worlds, uploads, settings.
export function FolderBackups({
  server,
  containers,
  data,
  running,
  when,
  onDone,
  lang,
}: {
  server: Server;
  containers: Container[] | null;
  data: BackupList | null;
  running: boolean;
  when: (v?: string) => string;
  onDone: () => Promise<unknown>;
  lang: Language;
}) {
  const t = copy[lang];
  const [open, setOpen] = useState<Container | null>(null);
  const [folders, setFolders] = useState<Folder[] | null>(null);
  const [chosen, setChosen] = useState<string[]>([]);
  const [other, setOther] = useState('');
  const [keep, setKeep] = useState(0);
  const [error, setError] = useState('');
  const planOf = (c: Container) =>
    data?.plans.find((p) => p.files && p.serverId === server.id && p.container === c.name);
  useEffect(() => {
    if (!open) return;
    let active = true;
    const plan = planOf(open);
    setFolders(null);
    setError('');
    setOther('');
    setChosen(plan?.paths || []);
    setKeep(plan?.keep || 0);
    api
      .folders(server.id, open.id)
      .then((list) => {
        if (!active) return;
        setFolders(list);
        if (!plan) setChosen(suggestedFolders(open.image, list));
      })
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [open?.id]);
  const off = !server.backup || !data?.available;
  const extra = chosen.filter((p) => !folders?.some((f) => f.path === p));
  const total = (folders || [])
    .filter((f) => chosen.includes(f.path) && f.size > 0)
    .reduce((n, f) => n + f.size, 0);
  const toggle = (path: string) =>
    setChosen((l) => (l.includes(path) ? l.filter((p) => p !== path) : [...l, path]));
  const act = async (work: () => Promise<unknown>) => {
    try {
      await work();
    } catch (e) {
      return formatApiError(e, lang);
    }
    setOpen(null);
    await onDone();
    return '';
  };
  return (
    <section className="panel" aria-label={t.flTitle}>
      <div className="panel-head">
        <div>
          <h2>{t.flTitle}</h2>
          <p className="muted tiny">{t.flHelp}</p>
        </div>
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
            {containers
              ?.filter((c) => !c.engine)
              .map((c) => {
                const last = newest(data?.backups || [], server.id, c.name, true);
                const plan = planOf(c);
                return (
                  <tr key={c.id}>
                    <td>
                      <b>{c.name}</b>
                      <small className="muted block">{c.image}</small>
                    </td>
                    <td>{last ? when(last.startedAt) : t.bkNever}</td>
                    <td>
                      {plan ? (
                        <>
                          {t.bkKeep} {plan.keep}
                          <small className="muted block">
                            {t.bkNext} {when(plan.nextAt)}
                          </small>
                        </>
                      ) : (
                        t.bkNoPlan
                      )}
                    </td>
                    <td className="right">
                      <button
                        className="secondary small"
                        disabled={off}
                        aria-label={t.flChoose + ' · ' + c.name}
                        onClick={() => {
                          setFolders(null); // not those of the previous time
                          setChosen([]);
                          setOpen(c);
                        }}
                      >
                        {t.flChoose}
                      </button>
                    </td>
                  </tr>
                );
              })}
          </tbody>
        </table>
        {!containers && <p className="muted jobs-empty">{t.loading}</p>}
      </div>
      {open && (
        <AskDialog
          title={t.flChoose + ' · ' + open.name}
          action={t.flSave}
          lang={lang}
          onClose={() => setOpen(null)}
          run={() =>
            act(() =>
              !folders && !error && !planOf(open)
                ? Promise.reject(new Error(t.flMeasuring))
                : !keep && !planOf(open)
                  ? Promise.resolve()
                  : chosen.length || !keep
                    ? api.backupPlan(server.id, open.name, keep, chosen)
                    : Promise.reject(new Error(t.flNothing)),
            )
          }
        >
          {error && <div className="alert">{error}</div>}
          {isCrafty(open.image) && <p className="warning-box">{t.flCrafty}</p>}
          {!folders && !error && <p className="muted">{t.flMeasuring}</p>}
          {folders && !folders.length && <p className="muted">{t.flNoFolders}</p>}
          <div className="folder-list">
            {folders?.map((f) => (
              <label className="checkbox-row" key={f.path}>
                <input
                  type="checkbox"
                  checked={chosen.includes(f.path)}
                  onChange={() => toggle(f.path)}
                />
                <span>
                  <span className="mono">{f.path}</span>{' '}
                  <b>{f.size >= 0 ? formatBytes(f.size) : ''}</b>
                  <small className="muted block mono">{f.source}</small>
                </span>
              </label>
            ))}
            {extra.map((p) => (
              <label className="checkbox-row" key={p}>
                <input type="checkbox" checked onChange={() => toggle(p)} />
                <span className="mono">{p}</span>
              </label>
            ))}
          </div>
          <label>
            {t.flOther}
            <span className="folder-add">
              <input
                className="mono"
                placeholder="/data/world"
                value={other}
                onChange={(e) => setOther(e.target.value)}
              />
              <button
                type="button"
                className="secondary small"
                disabled={!folderPath(other)}
                onClick={() => {
                  const p = folderPath(other);
                  setChosen((l) => (l.includes(p) ? l : [...l, p]));
                  setOther('');
                }}
              >
                {t.flAdd}
              </button>
            </span>
          </label>
          <label>
            {t.bkDaily}
            <select value={keep} onChange={(e) => setKeep(Number(e.target.value))}>
              <option value={0}>{t.bkNoPlan}</option>
              {[...new Set([1, 2, 3, 7, 14, ...(keep ? [keep] : [])])]
                .sort((a, b) => a - b)
                .map((n) => (
                  <option key={n} value={n}>
                    {t.bkKeep} {n}
                  </option>
                ))}
            </select>
          </label>
          {total > 0 && (
            <p className="muted tiny">
              {t.flTotal} <b>{formatBytes(total)}</b>
              {keep > 0 && ' × ' + keep}. {t.flSpace}
            </p>
          )}
          {open.state === 'running' && <p className="muted tiny">{t.flLive}</p>}
          <button
            type="button"
            className="secondary"
            disabled={!chosen.length || running}
            onClick={async () =>
              setError(await act(() => api.startBackup(server.id, open.name, chosen)))
            }
          >
            {running ? t.bkRunning : t.bkNow}
          </button>
        </AskDialog>
      )}
    </section>
  );
}
