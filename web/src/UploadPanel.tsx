import { useEffect, useState } from 'react';
import type { Upload, UploadedVersion, UploadList } from './types';
import type { GitChoice } from './GitPanel';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// A new version of a project that does not come from Git: receive the archive,
// show what it would change, and only then offer to apply it.
export function UploadPanel({
  server,
  project,
  file,
  lang,
  onChoose,
}: {
  server: string;
  project: string;
  file: string;
  lang: Language;
  onChoose: (c: GitChoice) => void;
}) {
  const t = copy[lang];
  const [archive, setArchive] = useState<File | null>(null);
  const [progress, setProgress] = useState<number | null>(null);
  const [found, setFound] = useState<Upload | null>(null);
  const [past, setPast] = useState<UploadedVersion[]>([]);
  const [error, setError] = useState('');
  useEffect(() => {
    api.uploads(server, project).then(setPast, () => {});
  }, [server, project]);
  const send = async () => {
    if (!archive) return;
    setError('');
    setProgress(0);
    try {
      setFound(await api.stageUpload(server, project, file, archive, setProgress));
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setProgress(null);
    }
  };
  const list = (title: string, l: UploadList, open = false) =>
    l.total > 0 && (
      <details open={open} key={title}>
        <summary>
          {title} ({l.total})
        </summary>
        <ul className="mono tiny">
          {l.files.map((f) => (
            <li key={f}>{f}</li>
          ))}
          {l.total > l.files.length && <li>… +{l.total - l.files.length}</li>}
        </ul>
      </details>
    );
  const news = found && found.added.total + found.changed.total + found.removed.total;
  const stranger = found && !found.same && !found.changed.total;
  return (
    <div className="versions">
      <h3>{t.ulTitle}</h3>
      <p className="muted tiny">{t.ulHelp}</p>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      <form
        className="upload-form"
        onSubmit={(e) => {
          e.preventDefault();
          void send();
        }}
      >
        <label>
          {t.imArchive}
          <input
            type="file"
            accept=".zip,.tar,.tgz,.gz"
            disabled={progress !== null}
            onChange={(e) => {
              setArchive(e.target.files?.[0] || null);
              setFound(null);
              setError('');
            }}
          />
        </label>
        {!found && (
          <button className="primary small" disabled={!archive || progress !== null}>
            {progress === null
              ? t.ulLook
              : progress < 1
                ? Math.round(progress * 100) + ' %'
                : t.ulComparing}
          </button>
        )}
      </form>
      {found && (
        <>
          {stranger && <p className="warning-box">⚠ {t.ulStranger}</p>}
          {found.edited.total > 0 && (
            <div className="warning-box">⚠ {list(t.ulEdited, found.edited, true)}</div>
          )}
          {list(t.ulChanged, found.changed)}
          {list(t.ulAdded, found.added)}
          {list(t.ulRemoved, found.removed)}
          {list(t.ulKept, found.kept, true)}
          {news ? (
            <>
              <p className="muted tiny">{t.ulData}</p>
              <button
                className="primary small"
                onClick={() => onChoose({ upload: found.id, name: archive?.name || '' })}
              >
                {t.ulContinue}
              </button>
            </>
          ) : (
            <p>✓ {t.ulNothing}</p>
          )}
        </>
      )}
      {past.length > 0 && !found && (
        <>
          <h3>{t.ulPast}</h3>
          <ul className="compose-changes">
            {past.map((v, i) => (
              <li key={v.id}>
                <span>
                  {v.name} <small className="muted">{new Date(v.at).toLocaleString(lang)}</small>
                </span>
                {i === 0 && (
                  <button
                    className="secondary small"
                    onClick={() => onChoose({ back: v.id, name: v.name })}
                  >
                    {t.ulBack}
                  </button>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}
