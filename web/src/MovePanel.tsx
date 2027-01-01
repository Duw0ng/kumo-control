import { useEffect, useState } from 'react';
import type { Job, MovePlan, Server } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { formatBytes } from './usage';
import { copy, type Language } from './i18n';

// Carries a project to another server: check both, say what would happen, and
// only then do it.
export function MovePanel({
  server,
  servers,
  project,
  busy,
  lang,
  onJob,
}: {
  server: Server;
  servers: Server[];
  project: string;
  busy: boolean;
  lang: Language;
  onJob: (j: Job) => void;
}) {
  const t = copy[lang];
  const others = servers.filter(
    (s) => s.id !== server.id && (!s.level || s.level === 'manage') && s.terminal && s.control,
  );
  const [to, setTo] = useState(others.length === 1 ? others[0].id : '');
  const [plan, setPlan] = useState<MovePlan | null>(null);
  const [error, setError] = useState('');
  const [keep, setKeep] = useState(false);
  const [name, setName] = useState('');
  const [sending, setSending] = useState(false);
  useEffect(() => {
    setPlan(null);
    setError('');
    if (!to) return;
    let active = true;
    api
      .movePlan(server.id, project, to)
      .then((p) => active && setPlan(p))
      .catch((e) => active && setError(formatApiError(e, lang)));
    return () => {
      active = false;
    };
  }, [server.id, project, to, lang]);
  const problems: Record<string, string> = {
    files: t.mvFiles,
    name: t.mvName,
    home: t.mvHome,
    compose: t.mvCompose,
    taken: t.mvTaken,
    absolute: t.mvAbsolute,
    container: t.mvContainer,
    container_name: t.mvContainerName,
    bind: t.mvBind,
    port: t.mvPort,
    volume: t.mvVolume,
    volume_driver: t.mvDriver,
    image_arch: t.mvImageArch,
    space: t.mvSpace,
  };
  const notes: Record<string, string> = {
    arch: t.mvArch,
    network: t.mvNetwork,
    anonymous: t.mvAnonymous,
  };
  const target = others.find((s) => s.id === to)?.name || '';
  if (!others.length) return <p className="warning-box">{t.mvNoServers}</p>;
  return (
    <form
      onSubmit={async (e) => {
        e.preventDefault();
        setSending(true);
        setError('');
        try {
          onJob(await api.moveProject(server.id, project, { to, keep, confirmName: name }));
        } catch (e) {
          setError(formatApiError(e, lang));
          setSending(false);
        }
      }}
    >
      <h3>{t.mvTitle}</h3>
      <p className="muted tiny">{t.mvHelp}</p>
      <label className="permission-field">
        {t.mvTo}
        <select value={to} onChange={(e) => setTo(e.target.value)}>
          <option value="">{t.mvChoose}</option>
          {others.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>
      </label>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {to && !plan && !error && <p className="muted">{t.mvChecking}</p>}
      {plan && plan.problems.length > 0 && (
        <div className="warning-box">
          <b>{t.mvCannot}</b>
          <ul>
            {plan.problems.map((p) => (
              <li key={p.code + p.detail}>
                {problems[p.code] || p.code} {p.detail && <code>{p.detail}</code>}
              </li>
            ))}
          </ul>
        </div>
      )}
      {plan && !plan.problems.length && (
        <>
          <ul className="move-facts">
            <li>
              {t.mvServices}: <b>{plan.services.join(', ')}</b>
            </li>
            {plan.volumes.length > 0 && (
              <li>
                {t.mvVolumes}: <b>{plan.volumes.join(', ')}</b>
              </li>
            )}
            <li>
              {t.mvFolder}: <code>{plan.folder}</code> → <code>~/kumo/{plan.project}</code>
            </li>
            {plan.ports.length > 0 && (
              <li>
                {t.mvPorts}: <b>{plan.ports.join(', ')}</b>
              </li>
            )}
            <li>
              {t.mvSize}: <b>{formatBytes(plan.bytes)}</b> · {t.mvFree}: {formatBytes(plan.free)}
            </li>
          </ul>
          {plan.notes.map((n) => (
            <p className="warning-box" key={n.code + n.detail}>
              ⚠ {notes[n.code] || n.code} {n.detail && <code>{n.detail}</code>}
            </p>
          ))}
          {plan.running.length > 0 && <p className="warning-box">⚠ {t.mvDown}</p>}
          {plan.running.length > 0 && (
            <label className="checkbox-row">
              <input type="checkbox" checked={keep} onChange={(e) => setKeep(e.target.checked)} />
              <span>{t.mvKeep}</span>
            </label>
          )}
          <p className="muted tiny">{t.mvAfter}</p>
          <label className="permission-field">
            {t.mvType} <strong className="mono">{project}</strong>
            <input
              autoComplete="off"
              spellCheck={false}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <button className="primary" disabled={busy || sending || name !== project}>
            {sending ? t.loading : `${keep ? t.mvCopyTo : t.mvMoveTo} ${target}`}
          </button>
        </>
      )}
    </form>
  );
}
