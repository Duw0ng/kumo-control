import { useEffect, useRef, useState } from 'react';
import type { FileEntry, FileList, Server } from './types';
import { api } from './api';
import { ApiError, formatApiError } from './api-errors';
import {
  crumbs,
  formatSize,
  fromEditor,
  joinPath,
  lineEnding,
  parentPath,
  toEditor,
  validName,
  type LineEnding,
} from './files';
import { useDialogFocus } from './useDialogFocus';
import { copy, type Language } from './i18n';

interface Editing {
  path: string;
  original: string;
  text: string;
  revision: string; // empty for a new file
  ending: LineEnding;
}
type Ask =
  | { kind: 'mkdir' | 'create' }
  | { kind: 'rename' | 'delete'; entry: FileEntry }
  | { kind: 'sensitive'; entry: FileEntry; open: boolean }
  | { kind: 'replace'; file: File }
  | { kind: 'discard'; then: () => void };

export function FilesPage({
  servers,
  selected,
  onSelect,
  onEnable,
  onUnsaved,
  start = '',
  demo,
  lang,
}: {
  servers: Server[];
  selected: string;
  onSelect: (id: string) => void;
  onEnable: (s: Server) => void;
  start?: string; // first folder to show
  onUnsaved: (unsaved: boolean) => void; // leaving now would lose something
  demo: boolean;
  lang: Language;
}) {
  const t = copy[lang];
  const server = servers.find((s) => s.id === selected);
  const [list, setList] = useState<FileList | null>(null);
  const [path, setPath] = useState(''); // empty: the user's home
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [editing, setEditing] = useState<Editing | null>(null);
  const [ask, setAsk] = useState<Ask | null>(null);
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [progress, setProgress] = useState<{ name: string; ratio: number } | null>(null);
  const [address, setAddress] = useState('');
  const cancelUpload = useRef<(() => void) | null>(null);
  const picker = useRef<HTMLInputElement>(null);
  const latest = useRef(0);
  const allowed = !demo && !!server?.terminal;
  const dirty = !!editing && editing.text !== editing.original;

  const load = async (target: string) => {
    const turn = ++latest.current;
    setLoading(true);
    setError('');
    try {
      const l = await api.files(selected, target);
      if (turn !== latest.current) return;
      setList(l);
      setPath(l.path);
      setAddress(l.path);
    } catch (e) {
      if (turn === latest.current) setError(formatApiError(e, lang));
    } finally {
      if (turn === latest.current) setLoading(false);
    }
  };
  useEffect(() => {
    setList(null);
    setEditing(null);
    setMessage('');
    setError('');
    if (allowed) void load(start);
    return () => {
      latest.current++;
      cancelUpload.current?.();
    };
  }, [selected, allowed]);
  useEffect(() => {
    if (!dirty && !progress) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [dirty, !!progress]);

  useDialogFocus(ask?.kind || '');
  const unsaved = dirty || !!progress;
  useEffect(() => {
    onUnsaved(unsaved);
    return () => onUnsaved(false);
  }, [unsaved]);
  const guard = (then: () => void) => (dirty ? setAsk({ kind: 'discard', then }) : then());
  const go = (target: string) =>
    guard(() => {
      setEditing(null);
      setMessage('');
      void load(target);
    });
  const run = async (work: () => Promise<unknown>, done: string) => {
    setBusy(true);
    setError('');
    setMessage('');
    try {
      await work();
      setMessage(done);
      setAsk(null);
      await load(path);
    } catch (e) {
      setAsk(null);
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const open = async (entry: FileEntry, accepted = false) => {
    if (entry.sensitive && !accepted) return setAsk({ kind: 'sensitive', entry, open: true });
    setAsk(null);
    setBusy(true);
    setError('');
    setMessage('');
    try {
      const f = await api.fileText(selected, joinPath(path, entry.name), accepted);
      const text = toEditor(f.text);
      setEditing({
        path: f.path,
        original: text,
        text,
        revision: f.revision,
        ending: lineEnding(f.text),
      });
    } catch (e) {
      if (e instanceof ApiError && e.code === 'file_sensitive')
        setAsk({ kind: 'sensitive', entry, open: true });
      else setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const download = (entry: FileEntry, accepted = false) => {
    if (entry.sensitive && !accepted) return setAsk({ kind: 'sensitive', entry, open: false });
    setAsk(null);
    const a = document.createElement('a');
    a.href = api.downloadUrl(selected, joinPath(path, entry.name), accepted);
    a.download = entry.name;
    a.click();
  };
  const save = async () => {
    if (!editing) return;
    setBusy(true);
    setError('');
    setMessage('');
    try {
      const saved = await api.saveFile(
        selected,
        editing.path,
        fromEditor(editing.text, editing.ending),
        editing.revision,
      );
      // Keep what was typed while the save was on its way.
      setEditing((now) =>
        now?.path === editing.path
          ? { ...now, original: editing.text, revision: saved.revision }
          : now,
      );
      setMessage(t.fSaved);
      void load(path);
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const upload = (file: File, replace = false) => {
    setAsk(null);
    if (!replace && list?.entries.some((e) => e.name === file.name))
      return setAsk({ kind: 'replace', file });
    setError('');
    setMessage('');
    setProgress({ name: file.name, ratio: 0 });
    const job = api.upload(selected, joinPath(path, file.name), file, replace, (ratio) =>
      setProgress({ name: file.name, ratio }),
    );
    cancelUpload.current = job.cancel;
    job.done
      .then(() => {
        setMessage(t.fUploaded + ' ' + file.name);
        return load(path);
      })
      .catch((e) => {
        if (e instanceof ApiError && e.code === 'file_exists') setAsk({ kind: 'replace', file });
        else if (!(e instanceof ApiError && e.code === 'upload_cancelled'))
          setError(formatApiError(e, lang));
      })
      .finally(() => {
        cancelUpload.current = null;
        setProgress(null);
      });
  };
  const begin = (next: Ask, value = '') => {
    setName(value);
    setAsk(next);
  };
  const submit = () => {
    if (!ask) return;
    const at = (n: string) => joinPath(path, n);
    switch (ask.kind) {
      case 'mkdir':
        return run(() => api.changeFile(selected, 'mkdir', at(name)), t.fCreated);
      case 'create':
        setAsk(null);
        return setEditing({ path: at(name), original: '', text: '', revision: '', ending: 'lf' });
      case 'rename':
        return run(
          () => api.changeFile(selected, 'rename', at(ask.entry.name), at(name)),
          t.fRenamed,
        );
      case 'delete':
        return run(() => api.changeFile(selected, 'delete', at(ask.entry.name)), t.fDeleted);
      case 'sensitive':
        return ask.open ? open(ask.entry, true) : download(ask.entry, true);
      case 'replace':
        return upload(ask.file, true);
      case 'discard':
        setAsk(null);
        return ask.then();
    }
  };
  const naming = ask && ['mkdir', 'create', 'rename'].includes(ask.kind);
  const head = (
    <div className="page-head">
      <div>
        <h1>{t.files}</h1>
        <p>{t.fSub}</p>
      </div>
      <select
        aria-label={t.servers}
        value={selected}
        onChange={(e) => {
          const id = e.target.value;
          guard(() => onSelect(id));
        }}
      >
        {servers.map((s) => (
          <option key={s.id} value={s.id}>
            {s.name}
          </option>
        ))}
      </select>
    </div>
  );
  if (!allowed)
    return (
      <>
        {head}
        <div className="empty">
          <p>{demo ? t.notInDemo : t.fNeedsPermission}</p>
          {server && !demo && (
            <button className="primary" onClick={() => onEnable(server)}>
              {t.terminalEnable}
            </button>
          )}
        </div>
      </>
    );
  return (
    <>
      {head}
      {message && (
        <div className="success" role="status">
          {message}
        </div>
      )}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {progress && (
        <div className="panel upload" role="status">
          <span>
            {t.fUploading} {progress.name} · {Math.round(progress.ratio * 100)}%
          </span>
          <progress max={1} value={progress.ratio} aria-label={progress.name} />
          <button className="small" onClick={() => cancelUpload.current?.()}>
            {t.cancel}
          </button>
        </div>
      )}
      {editing ? (
        <section className="panel editor">
          <div className="panel-head">
            <div>
              <h2 className="mono">
                {editing.path}
                {dirty && ' •'}
              </h2>
              <p className="muted tiny">
                {editing.ending === 'mixed'
                  ? t.fMixed
                  : editing.revision
                    ? t.fEditHelp
                    : t.fNewHelp}
              </p>
            </div>
            <div className="action-row">
              <button
                className="secondary"
                disabled={busy}
                onClick={() =>
                  guard(() => {
                    setEditing(null);
                    setError('');
                  })
                }
              >
                {t.close}
              </button>
              <button
                className="primary"
                disabled={busy || editing.ending === 'mixed' || (!dirty && editing.revision !== '')}
                onClick={save}
              >
                {busy ? t.loading : t.fSave}
              </button>
            </div>
          </div>
          <textarea
            className="editor-text"
            aria-label={editing.path}
            spellCheck={false}
            autoFocus
            readOnly={editing.ending === 'mixed'}
            value={editing.text}
            onChange={(e) => setEditing({ ...editing, text: e.target.value })}
            onKeyDown={(e) => {
              if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                e.preventDefault();
                if (dirty && !busy && editing.ending !== 'mixed') void save();
              }
            }}
          />
        </section>
      ) : (
        <section
          className="panel"
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            const file = e.dataTransfer.files[0];
            if (file && !progress && list) upload(file);
          }}
        >
          <div className="panel-head">
            <nav className="crumbs" aria-label={t.fPath}>
              {crumbs(path || '/').map((c) => (
                <button key={c.path} className="small" onClick={() => go(c.path)}>
                  {c.name}
                </button>
              ))}
            </nav>
            <div className="filters">
              <button className="small" disabled={!list || busy} onClick={() => go(path)}>
                ↻ {t.refresh}
              </button>
              <button className="small" disabled={!list} onClick={() => begin({ kind: 'mkdir' })}>
                {t.fNewFolder}
              </button>
              <button className="small" disabled={!list} onClick={() => begin({ kind: 'create' })}>
                {t.fNewFile}
              </button>
              <button
                className="small accent-text"
                disabled={!list || !!progress}
                onClick={() => picker.current?.click()}
              >
                {t.fUpload}
              </button>
              <input
                ref={picker}
                type="file"
                hidden
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  e.target.value = '';
                  if (file) upload(file);
                }}
              />
            </div>
          </div>
          <form
            className="address"
            onSubmit={(e) => {
              e.preventDefault();
              go(address);
            }}
          >
            <input
              className="mono"
              aria-label={t.fPath}
              spellCheck={false}
              value={address}
              onChange={(e) => setAddress(e.target.value)}
            />
            <button className="small">{t.fGo}</button>
          </form>
          <div className={'table-scroll' + (loading ? ' stale' : '')}>
            <table className="files">
              <thead>
                <tr>
                  <th>{t.name}</th>
                  <th>{t.invSize}</th>
                  <th>{t.fChanged}</th>
                  <th>{t.fMode}</th>
                  <th>{t.actions}</th>
                </tr>
              </thead>
              <tbody>
                {list && list.path !== '/' && (
                  <tr>
                    <td colSpan={5}>
                      <button className="file-name" onClick={() => go(parentPath(list.path))}>
                        📁 ..
                      </button>
                    </td>
                  </tr>
                )}
                {list?.entries.map((f) => (
                  <tr key={f.name}>
                    <td>
                      <button
                        className="file-name"
                        disabled={busy || f.type === 'other'}
                        onClick={() => (f.folder ? go(joinPath(list.path, f.name)) : void open(f))}
                      >
                        {f.folder ? '📁' : f.sensitive ? '🔑' : '📄'} {f.name}
                      </button>
                      {f.target && <small className="muted mono"> → {f.target}</small>}
                    </td>
                    <td className="usage">{f.folder ? '—' : formatSize(f.size)}</td>
                    <td className="muted">
                      {new Date(f.changedAt).toLocaleString(lang === 'es' ? 'es-419' : 'en-GB', {
                        dateStyle: 'short',
                        timeStyle: 'short',
                        hour12: false,
                      })}
                    </td>
                    <td className="mono muted">{f.mode}</td>
                    <td>
                      <div className="action-row">
                        {!f.folder && f.type !== 'other' && (
                          <button className="small" onClick={() => download(f)}>
                            {t.fDownload}
                          </button>
                        )}
                        <button
                          className="small"
                          onClick={() => begin({ kind: 'rename', entry: f }, f.name)}
                        >
                          {t.fRename}
                        </button>
                        <button
                          className="small"
                          onClick={() => setAsk({ kind: 'delete', entry: f })}
                        >
                          {t.fDelete}
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!list && !error && <p className="muted jobs-empty">{t.loading}</p>}
            {list?.entries.length === 0 && <p className="muted jobs-empty">{t.fEmpty}</p>}
            {list?.truncated && <p className="muted jobs-empty">{t.fTruncated}</p>}
          </div>
        </section>
      )}
      {ask && (
        <div className="overlay">
          <form
            className="modal narrow"
            role="dialog"
            aria-modal="true"
            aria-labelledby="file-ask"
            onKeyDown={(e) => e.key === 'Escape' && !busy && setAsk(null)}
            onSubmit={(e) => {
              e.preventDefault();
              void submit();
            }}
          >
            <h2 id="file-ask">
              {
                {
                  mkdir: t.fNewFolder,
                  create: t.fNewFile,
                  rename: t.fRename,
                  delete: t.fDelete,
                  sensitive: t.fSensitive,
                  replace: t.fReplace,
                  discard: t.fDiscard,
                }[ask.kind]
              }
            </h2>
            {'entry' in ask && (
              <p className="confirm-target mono">{joinPath(path, ask.entry.name)}</p>
            )}
            {ask.kind === 'replace' && (
              <p className="confirm-target mono">{joinPath(path, ask.file.name)}</p>
            )}
            <p className="muted">
              {ask.kind === 'delete'
                ? ask.entry.type === 'dir'
                  ? t.fDeleteFolderHelp
                  : ask.entry.type === 'link'
                    ? t.fDeleteLinkHelp
                    : t.fDeleteHelp
                : ask.kind === 'sensitive'
                  ? t.fSensitiveHelp
                  : ask.kind === 'replace'
                    ? t.fReplaceHelp
                    : ask.kind === 'discard'
                      ? t.fDiscardHelp
                      : ''}
            </p>
            {naming && (
              <label>
                {t.name}
                <input
                  autoFocus
                  autoComplete="off"
                  spellCheck={false}
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </label>
            )}
            <div className="modal-footer">
              <button
                type="button"
                className="secondary"
                autoFocus={!naming}
                disabled={busy}
                onClick={() => setAsk(null)}
              >
                {t.cancel}
              </button>
              <button
                className="primary"
                disabled={
                  busy ||
                  (!!naming &&
                    (!validName(name) || !!list?.entries.some((entry) => entry.name === name)))
                }
              >
                {busy ? t.loading : t.confirm}
              </button>
            </div>
          </form>
        </div>
      )}
    </>
  );
}
