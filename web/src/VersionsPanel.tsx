import { useEffect, useState } from 'react';
import type { ComposeVersion, VersionFile } from './types';
import { api } from './api';
import { formatApiError } from './api-errors';
import { lineDiff } from './domains';
import { copy, type Language } from './i18n';

// Earlier files of a Compose project, kept on its own server.
export function VersionsPanel({
  server,
  project,
  lang,
  onRestored,
}: {
  server: string;
  project: string;
  lang: Language;
  onRestored: () => void;
}) {
  const t = copy[lang];
  const [list, setList] = useState<ComposeVersion[] | null>(null);
  const [chosen, setChosen] = useState('');
  const [files, setFiles] = useState<VersionFile[] | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    api
      .versions(server, project)
      .then(setList)
      .catch((e) => setError(formatApiError(e, lang)));
  }, [server, project, lang]);
  const look = async (id: string) => {
    setChosen(id === chosen ? '' : id);
    setFiles(null);
    setError('');
    if (id === chosen) return;
    try {
      setFiles(await api.version(server, project, id));
    } catch (e) {
      setError(formatApiError(e, lang));
    }
  };
  const restore = async (id: string) => {
    setBusy(true);
    setError('');
    try {
      await api.restoreVersion(server, project, id);
      onRestored();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="versions">
      <h3>{t.vsTitle}</h3>
      <p className="muted tiny">{t.vsHelp}</p>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {!list && !error && <p className="muted">{t.loading}</p>}
      {list && !list.length && <p className="muted">{t.vsNone}</p>}
      <ul className="compose-changes">
        {list?.map((v) => (
          <li key={v.id}>
            <strong>{new Date(v.at).toLocaleString(lang)}</strong>
            {v.current ? (
              <span className="pill ok">{t.vsCurrent}</span>
            ) : (
              <button
                className="secondary small"
                aria-expanded={chosen === v.id}
                onClick={() => look(v.id)}
              >
                {t.vsCompare}
              </button>
            )}
            {chosen === v.id && files && (
              <div className="version-files">
                {files
                  .filter((f) => !f.hidden || v.changed.includes(f.path))
                  .map((f) => {
                    const changed = v.changed.includes(f.path);
                    return (
                      <div key={f.path}>
                        <p className="mono tiny">{f.path}</p>
                        {!changed ? (
                          <p className="muted tiny">{t.vsSame}</p>
                        ) : f.hidden ? (
                          <p className="muted tiny">{t.vsHidden}</p>
                        ) : (
                          <pre className="command diff">
                            {lineDiff(f.now, f.then).map((l, i) => (
                              <span key={i} data-kind={l.kind}>
                                {l.kind + ' ' + l.text + '\n'}
                              </span>
                            ))}
                          </pre>
                        )}
                      </div>
                    );
                  })}
                <button className="primary small" disabled={busy} onClick={() => restore(v.id)}>
                  {t.vsRestore}
                </button>
              </div>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
