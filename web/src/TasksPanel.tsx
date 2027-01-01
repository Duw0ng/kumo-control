import { useEffect, useState } from 'react';
import type { Server, Task, TaskChange, Tasks } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { clock, describe } from './schedule';
import { TaskDialog } from './TaskDialog';
import { copy, type Language } from './i18n';

const length = (s: number) =>
  s < 60 ? `${s} s` : s < 3600 ? `${Math.round(s / 60)} min` : `${(s / 3600).toFixed(1)} h`;

// Scheduled tasks. They live in the server, so they run with Kumo closed.
export function TasksPanel({ server, lang }: { server: Server; lang: Language }) {
  const t = copy[lang];
  const [data, setData] = useState<Tasks | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [open, setOpen] = useState<Task | 'new' | null>(null);
  const [asked, setAsked] = useState<Task | null>(null);
  const [output, setOutput] = useState<{ task: Task; text: string } | null>(null);
  useEffect(() => {
    if (!server.terminal) return;
    let active = true;
    api
      .tasks(server.id)
      .then((d) => active && setData(d))
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [server.id, server.terminal, lang]);
  // While something runs, look again until it ends.
  const running = data?.tasks.some((x) => x.since);
  useEffect(() => {
    if (!running) return;
    const timer = setTimeout(
      () =>
        api
          .tasks(server.id)
          .then(setData)
          .catch((e) => setError(formatApiError(e, lang))),
      4000,
    );
    return () => clearTimeout(timer);
  }, [data, running, server.id, lang]);
  if (!server.terminal) return <p className="muted jobs-empty">{t.tkPermission}</p>;
  const change = async (c: TaskChange) => {
    setBusy(true);
    setError('');
    setAsked(null);
    try {
      setData(await api.changeTask(server.id, c));
      return '';
    } catch (e) {
      return formatApiError(e, lang);
    } finally {
      setBusy(false);
    }
  };
  const act = (action: TaskChange['action'], task: Task) =>
    void change({ id: task.id, action, name: task.name }).then(setError);
  const show = async (task: Task) => {
    setError('');
    try {
      setOutput({ task, text: (await api.taskOutput(server.id, task.id)).text });
    } catch (e) {
      setError(formatApiError(e, lang));
    }
  };
  const date = (v: string | number) =>
    clock(new Date(typeof v === 'number' ? v * 1000 : v), data?.zone || '', lang);
  return (
    <div className="tasks">
      {open && (
        <TaskDialog
          task={open === 'new' ? null : open}
          zone={data ? data.zone + ', ' + date(data.now) : ''}
          lang={lang}
          onSave={async (c) => {
            const failure = await change(c);
            if (!failure) setOpen(null);
            return failure;
          }}
          onClose={() => setOpen(null)}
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
          <div className="monitor-note oracle">
            <span className="muted tiny">
              {t.tkHelp} {t.tkUser} <b>{data.user}</b>. {t.tkZone} <b>{data.zone}</b> (
              {date(data.now)}).
            </span>
            <button className="primary small" disabled={busy} onClick={() => setOpen('new')}>
              + {t.tkNew}
            </button>
          </div>
          {!data.active && <p className="warning-box monitor-note">⚠ {t.tkOff}</p>}
          {asked && (
            <div className="warning-box" role="alertdialog" aria-label={t.tkDelete}>
              <p>
                <b>{asked.name}</b>
                <br />
                {t.tkDeleteHelp}
              </p>
              <div className="action-row">
                <button className="secondary small" onClick={() => setAsked(null)}>
                  {t.cancel}
                </button>
                <button
                  className="primary small"
                  disabled={busy}
                  onClick={() => act('delete', asked)}
                >
                  {t.tkDelete}
                </button>
              </div>
            </div>
          )}
          {data.tasks.length === 0 ? (
            <p className="muted jobs-empty">{t.tkNone}</p>
          ) : (
            <ul className="task-list">
              {data.tasks.map((x) => {
                const last = x.runs[0];
                return (
                  <li key={x.id}>
                    <div className="task-what">
                      <b>{x.name}</b>{' '}
                      {x.since ? (
                        <span className="pill warn">{t.tkRunning}</span>
                      ) : x.paused ? (
                        <span className="pill neutral">{t.tkPaused}</span>
                      ) : !last ? (
                        <span className="pill neutral">{t.tkNever}</span>
                      ) : last.code === 0 ? (
                        <span className="pill ok">{t.tkGood}</span>
                      ) : (
                        <span className="pill bad">
                          {t.tkBad} {last.code}
                        </span>
                      )}
                      <small className="muted block">
                        {describe(x.schedule, lang)}
                        {x.next && ` · ${t.tkNext}: ${date(x.next)}`}
                      </small>
                      {last && (
                        <small className="muted block">
                          {t.tkLast}: {date(last.at)} ({length(last.seconds)})
                          {x.runs.length > 1 && (
                            <span className="task-runs" aria-hidden="true">
                              {[...x.runs].reverse().map((r) => (
                                <i key={r.at} className={r.code ? 'bad' : ''} title={date(r.at)} />
                              ))}
                            </span>
                          )}
                        </small>
                      )}
                      <code className="task-command">{x.command.split('\n')[0]}</code>
                    </div>
                    <div className="action-row">
                      <button
                        className="secondary small"
                        disabled={busy || !!x.since}
                        onClick={() => act('run', x)}
                      >
                        ▶ {t.tkRun}
                      </button>
                      <button
                        className="secondary small"
                        disabled={!last && !x.since}
                        onClick={() => void show(x)}
                      >
                        {t.tkOutput}
                      </button>
                      <button
                        className="secondary small"
                        disabled={busy}
                        onClick={() => act(x.paused ? 'resume' : 'pause', x)}
                      >
                        {x.paused ? t.tkResume : t.tkPause}
                      </button>
                      <button
                        className="secondary small"
                        disabled={busy}
                        onClick={() => setOpen(x)}
                      >
                        {t.tkEdit}
                      </button>
                      <button
                        className="secondary small"
                        disabled={busy}
                        onClick={() => setAsked(x)}
                      >
                        {t.tkDelete}
                      </button>
                    </div>
                    {output?.task.id === x.id && (
                      <div className="task-output">
                        <pre className="command service-log" tabIndex={0}>
                          {output.text || t.tkEmpty}
                        </pre>
                        <button className="secondary small" onClick={() => setOutput(null)}>
                          {t.close}
                        </button>
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
          )}
          {data.others.length + data.timers.length > 0 && (
            <details className="risks monitor-note">
              <summary>
                {t.tkOthers} ({data.others.length + data.timers.length})
              </summary>
              <p className="muted tiny">{t.tkOthersHelp}</p>
              <ul className="plain-list">
                {data.others.map((o, i) => (
                  <li key={o.where + i}>
                    <span>
                      <code>{o.command}</code>
                      <small className="muted block">
                        {describe(o.schedule, lang)} · {o.where}
                        {o.user && ` · ${o.user}`}
                        {o.next && ` · ${t.tkNext}: ${date(o.next)}`}
                      </small>
                    </span>
                  </li>
                ))}
                {data.timers.map((x) => (
                  <li key={x.name}>
                    <span>
                      <code>{x.name}</code>
                      <small className="muted block">
                        systemd
                        {x.last ? ` · ${t.tkLast}: ${date(x.last)}` : ''}
                        {x.next ? ` · ${t.tkNext}: ${date(x.next)}` : ''}
                      </small>
                    </span>
                  </li>
                ))}
              </ul>
            </details>
          )}
        </>
      )}
    </div>
  );
}
