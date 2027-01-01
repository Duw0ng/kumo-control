import { useCallback, useEffect, useState } from 'react';
import type { GeneratedFile, Imported, Job, Server } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { composeFor, gitAddress, parseDockerRun, projectName } from './docker-run';
import { GitKey } from './GitKey';
import { CatalogPanel } from './CatalogPanel';
import { jobActive } from './job-state';
import { copy, type Language } from './i18n';

type Source = 'catalog' | 'git' | 'archive' | 'image' | 'run' | 'compose';

export function ImportPage({
  servers,
  selected,
  onSelect,
  onEnable,
  onJob,
  onRun,
  round,
  demo,
  lang,
}: {
  servers: Server[];
  selected: string;
  onSelect: (id: string) => void;
  onEnable: (s: Server) => void;
  onJob: (j: Job) => void;
  onRun: (server: string, project: string, file: string) => void;
  round: number; // grows when a run ends
  demo: boolean;
  lang: Language;
}) {
  const t = copy[lang];
  const server = servers.find((s) => s.id === selected);
  const allowed = !demo && !!server?.terminal;
  const [source, setSource] = useState<Source>('catalog');
  const [name, setName] = useState('');
  const [named, setNamed] = useState(false); // typed by hand
  const [url, setUrl] = useState('');
  const [branch, setBranch] = useState('');
  const [secret, setSecret] = useState(false);
  const [keyed, setKeyed] = useState(''); // project whose key was made
  const [file, setFile] = useState<File | null>(null);
  const [image, setImage] = useState('');
  const [inside, setInside] = useState('80');
  const [outside, setOutside] = useState('8080');
  const [open, setOpen] = useState(false);
  const [volume, setVolume] = useState('');
  const [command, setCommand] = useState('');
  const [compose, setCompose] = useState('');
  const [env, setEnv] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [note, setNote] = useState('');
  const [progress, setProgress] = useState<number | null>(null);
  const [cloning, setCloning] = useState<Job | null>(null);
  const [output, setOutput] = useState('');
  const [list, setList] = useState<string[]>([]);
  const [found, setFound] = useState<Imported | null>(null);
  const [drafts, setDrafts] = useState<GeneratedFile[]>([]);
  const [chosen, setChosen] = useState('');

  const suggest = (from: string) => !named && setName(projectName(from));
  const show = useCallback((p: Imported) => {
    setFound(p);
    setDrafts(p.propose);
    setChosen(p.compose[0] || '');
  }, []);
  const inspect = useCallback(
    (project: string) =>
      api
        .inspectImport(selected, project)
        .then(show)
        .catch((e) => setError(formatApiError(e, lang))),
    [selected, lang, show],
  );
  const refresh = useCallback(() => {
    if (allowed)
      api
        .imports(selected)
        .then(setList)
        .catch((e) => setError(formatApiError(e, lang)));
  }, [allowed, selected, lang]);
  useEffect(() => {
    setFound(null);
    setList([]);
    setError('');
    setCloning(null);
  }, [selected]);
  useEffect(refresh, [refresh, round]);

  useEffect(() => {
    if (!cloning || !jobActive(cloning)) return;
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const next = await api.job(cloning.id);
        const text = await api.jobOutput(cloning.id).catch(() => null);
        if (!active) return;
        if (text) setOutput(text.text);
        if (!jobActive(next)) {
          setCloning(next);
          refresh();
          if (next.status === 'succeeded') {
            setOutput('');
            void inspect(next.project!);
          } else setError(next.detail === 'import_exists' ? t.imTaken : t.imCloneFailed);
          return;
        }
      } catch (e) {
        if (active) setError(formatApiError(e, lang));
      }
      if (active) timer = setTimeout(poll, 1000);
    };
    void poll();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [cloning?.id]);

  const submit = async () => {
    setBusy(true);
    setError('');
    setNote('');
    setFound(null);
    setOutput('');
    try {
      if (source === 'git') {
        const j = await api.importGit(selected, name, url.trim(), branch.trim(), secret);
        setCloning(j);
        onJob(j);
        return;
      }
      if (source === 'archive') {
        if (!file) return;
        setProgress(0);
        show(await api.importArchive(selected, name, file, setProgress));
      } else {
        let text = compose;
        if (source === 'image')
          text = composeFor({
            image: image.trim(),
            ports: inside ? [(open ? '' : '127.0.0.1:') + (outside || inside) + ':' + inside] : [],
            volumes: volume.trim() ? ['datos:' + volume.trim()] : [],
            env: [],
            command: [],
            ignored: [],
          });
        if (source === 'run') {
          let spec;
          try {
            spec = parseDockerRun(command);
          } catch {
            return setError(t.imBadCommand);
          }
          if (spec.ignored.length) setNote(t.imIgnored + ' ' + spec.ignored.join(', '));
          text = composeFor(spec);
        }
        show(await api.importCompose(selected, name, text, env));
      }
      refresh();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
      setProgress(null);
    }
  };
  const save = async () => {
    if (!found) return;
    setBusy(true);
    setError('');
    try {
      for (const f of drafts) await api.saveFile(selected, found.dir + '/' + f.name, f.text, '');
      await inspect(found.name);
    } catch (e) {
      setError(formatApiError(e, lang));
      await inspect(found.name);
    } finally {
      setBusy(false);
    }
  };

  const cloningNow = !!cloning && jobActive(cloning);
  const kinds: Record<string, string> = {
    compose: 'Docker Compose',
    dockerfile: 'Dockerfile',
    node: 'Node.js',
    python: 'Python',
    go: 'Go',
    php: 'PHP',
    static: t.imStatic,
    unknown: t.imUnknown,
  };
  const notes: Record<string, string> = {
    port_guessed: t.imNotePort,
    command_guessed: t.imNoteCommand,
    django_dev: t.imNoteDjango,
    php_extensions: t.imNotePhp,
    no_start: t.imNoteStart,
    package_unreadable: t.imNotePackage,
    not_recognized: t.imNoteUnknown,
  };
  const tabs: [Source, string][] = [
    ['catalog', t.caTab],
    ['git', t.imGit],
    ['archive', t.imArchive],
    ['image', t.imImage],
    ['run', 'docker run'],
    ['compose', 'Compose'],
  ];
  const complete = {
    catalog: false,
    git: gitAddress(url) && (!secret || keyed === name),
    archive: !!file,
    image: !!image.trim(),
    run: !!command.trim(),
    compose: !!compose.trim(),
  }[source];
  return (
    <>
      <div className="page-head">
        <div>
          <h1>{t.imports}</h1>
          <p>{t.imSub}</p>
        </div>
        {!demo && (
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
        )}
      </div>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {note && <div className="alert">{note}</div>}
      {demo ? (
        <div className="empty">{t.notInDemo}</div>
      ) : !server ? (
        <div className="empty">{t.imNoServer}</div>
      ) : !allowed || !server.control ? (
        <div className="empty">
          <p>{allowed ? t.cmNeedsControl : t.cmNeedsTerminal}</p>
          {!allowed && (
            <button className="primary" onClick={() => onEnable(server)}>
              {t.cmGrant}
            </button>
          )}
        </div>
      ) : (
        <>
          <section className="panel import-panel">
            <div className="tabs" role="group" aria-label={t.imFrom}>
              {tabs.map(([id, label]) => (
                <button
                  key={id}
                  aria-pressed={source === id}
                  className={'small ' + (source === id ? 'active' : '')}
                  disabled={busy || cloningNow}
                  onClick={() => setSource(id)}
                >
                  {label}
                </button>
              ))}
            </div>
            {source === 'catalog' && (
              <CatalogPanel
                server={selected}
                taken={list}
                lang={lang}
                onReady={(project) => {
                  refresh();
                  onRun(selected, project, 'compose.yaml');
                }}
              />
            )}
            {source !== 'catalog' && (
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  void submit();
                }}
              >
                {source === 'git' && (
                  <div className="form-grid">
                    <label>
                      {t.imUrl}
                      <input
                        spellCheck={false}
                        placeholder="https://github.com/usuario/proyecto"
                        value={url}
                        onChange={(e) => {
                          setUrl(e.target.value);
                          if (/^(git@|ssh:)/.test(e.target.value)) setSecret(true);
                          suggest(e.target.value);
                        }}
                      />
                    </label>
                    <label>
                      {t.imBranch}
                      <input value={branch} onChange={(e) => setBranch(e.target.value)} />
                    </label>
                    <label className="checkbox-row">
                      <input
                        type="checkbox"
                        checked={secret}
                        onChange={(e) => setSecret(e.target.checked)}
                      />
                      <span>{t.gtPrivate}</span>
                    </label>
                  </div>
                )}
                {source === 'archive' && (
                  <label>
                    {t.imFile}
                    <input
                      type="file"
                      accept=".zip,.tar,.gz,.tgz"
                      onChange={(e) => {
                        const f = e.target.files?.[0] || null;
                        setFile(f);
                        if (f) suggest(f.name);
                      }}
                    />
                  </label>
                )}
                {source === 'image' && (
                  <>
                    <div className="form-grid">
                      <label>
                        {t.imImageName}
                        <input
                          placeholder="nginx:stable"
                          value={image}
                          onChange={(e) => {
                            setImage(e.target.value);
                            suggest(e.target.value);
                          }}
                        />
                      </label>
                      <label>
                        {t.imVolume}
                        <input
                          placeholder="/data"
                          value={volume}
                          onChange={(e) => setVolume(e.target.value)}
                        />
                      </label>
                      <label>
                        {t.imInside}
                        <input
                          inputMode="numeric"
                          pattern="[0-9]*"
                          value={inside}
                          onChange={(e) => setInside(e.target.value)}
                        />
                      </label>
                      <label>
                        {t.imOutside}
                        <input
                          inputMode="numeric"
                          pattern="[0-9]*"
                          value={outside}
                          onChange={(e) => setOutside(e.target.value)}
                        />
                      </label>
                    </div>
                    <label className="checkbox-row">
                      <input
                        type="checkbox"
                        checked={open}
                        onChange={(e) => setOpen(e.target.checked)}
                      />
                      <span>{t.imOpen}</span>
                    </label>
                  </>
                )}
                {source === 'run' && (
                  <label>
                    {t.imCommand}
                    <textarea
                      className="mono"
                      rows={5}
                      spellCheck={false}
                      placeholder="docker run -d -p 8080:80 nginx:stable"
                      value={command}
                      onChange={(e) => {
                        setCommand(e.target.value);
                        try {
                          const s = parseDockerRun(e.target.value);
                          suggest(s.name || s.image);
                        } catch {
                          // still being typed
                        }
                      }}
                    />
                  </label>
                )}
                {source === 'compose' && (
                  <div className="form-grid">
                    <label>
                      compose.yaml
                      <textarea
                        className="mono"
                        rows={12}
                        spellCheck={false}
                        value={compose}
                        onChange={(e) => setCompose(e.target.value)}
                      />
                    </label>
                    <label>
                      .env ({t.imOptional})
                      <textarea
                        className="mono"
                        rows={12}
                        spellCheck={false}
                        value={env}
                        onChange={(e) => setEnv(e.target.value)}
                      />
                    </label>
                  </div>
                )}
                <div className="form-grid">
                  <label>
                    {t.imName}
                    <input
                      required
                      pattern="[a-z0-9][a-z0-9_\-]{0,62}"
                      title={t.imNameHelp}
                      value={name}
                      onChange={(e) => {
                        setName(e.target.value);
                        setNamed(e.target.value !== '');
                      }}
                    />
                    <small className="muted">
                      {t.imFolder} ~/kumo/{name || '…'}
                    </small>
                  </label>
                </div>
                {source === 'git' && secret && (
                  <GitKey
                    server={selected}
                    name={name}
                    url={url}
                    lang={lang}
                    onReady={() => setKeyed(name)}
                  />
                )}
                <div className="modal-footer">
                  {progress !== null && <progress value={progress} max={1} aria-label={t.imFile} />}
                  <button className="primary" disabled={!complete || !name || busy || cloningNow}>
                    {busy || cloningNow ? t.loading : t.imImport}
                  </button>
                </div>
              </form>
            )}
            {(cloningNow || (output && !found)) && (
              <pre className="command compose-output">{output || t.loading}</pre>
            )}
          </section>
          {found && (
            <section className="panel import-panel" aria-label={t.imFound}>
              <div className="panel-head">
                <div>
                  <h2>{found.name}</h2>
                  <p className="muted tiny">
                    {kinds[found.kind]} · <span className="mono">{found.dir}</span>
                    {found.git && ' · ' + found.git + ' (' + found.branch + ')'}
                  </p>
                </div>
              </div>
              {found.notes.map((n) => (
                <p key={n} className="warning-box">
                  ⚠ {notes[n] || n}
                </p>
              ))}
              {found.env.length > 0 && (
                <p className="warning-box">
                  ⚠ {t.imEnv} <span className="mono">{found.env.join(', ')}</span>
                </p>
              )}
              {found.kind !== 'compose' && drafts.length > 0 && (
                <>
                  <p>{t.imPropose}</p>
                  {drafts.map((f, i) => (
                    <label key={f.name}>
                      <span className="mono">{f.name}</span>
                      <textarea
                        className="mono"
                        rows={Math.min(16, f.text.split('\n').length + 1)}
                        spellCheck={false}
                        value={f.text}
                        onChange={(e) =>
                          setDrafts(
                            drafts.map((d, j) => (j === i ? { ...d, text: e.target.value } : d)),
                          )
                        }
                      />
                    </label>
                  ))}
                  <div className="modal-footer">
                    <button className="primary" disabled={busy} onClick={save}>
                      {t.imSave}
                    </button>
                  </div>
                </>
              )}
              {found.kind === 'compose' && (
                <div className="modal-footer">
                  {found.compose.length > 1 && (
                    <select
                      aria-label={t.imWhich}
                      value={chosen}
                      onChange={(e) => setChosen(e.target.value)}
                    >
                      {found.compose.map((f) => (
                        <option key={f}>{f}</option>
                      ))}
                    </select>
                  )}
                  <button className="primary" onClick={() => onRun(selected, found.name, chosen)}>
                    {t.imReview}
                  </button>
                </div>
              )}
            </section>
          )}
          <section className="panel" aria-label={t.imList}>
            <div className="panel-head">
              <h2>
                {t.imList} <span className="count">{list.length}</span>
              </h2>
            </div>
            <ul className="compose-changes import-list">
              {list.map((p) => (
                <li key={p}>
                  <strong>{p}</strong>
                  <button
                    className="secondary small"
                    onClick={() => {
                      setError('');
                      void inspect(p);
                    }}
                  >
                    {t.imOpenProject}
                  </button>
                </li>
              ))}
              {!list.length && <li className="muted">{t.imNone}</li>}
            </ul>
          </section>
        </>
      )}
    </>
  );
}
