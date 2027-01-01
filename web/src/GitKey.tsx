import { useState } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import { deployKeyPage } from './docker-run';
import { copy, type Language } from './i18n';

// The key a new project uses to read its private repository.
export function GitKey({
  server,
  name,
  url,
  lang,
  onReady,
}: {
  server: string;
  name: string;
  url: string;
  lang: Language;
  onReady: () => void;
}) {
  const t = copy[lang];
  const [made, setMade] = useState({ name: '', key: '' });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const key = made.name === name ? made.key : '';
  const page = deployKeyPage(url);
  return (
    <div className="git-key">
      <p className="muted tiny">{t.gtKeyHelp}</p>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      {!key ? (
        <button
          type="button"
          className="secondary small"
          disabled={!name || busy}
          onClick={async () => {
            setBusy(true);
            setError('');
            setCopied(false);
            try {
              const r = await api.gitKey(server, name);
              setMade({ name, key: r.key });
              onReady();
            } catch (e) {
              setError(formatApiError(e, lang));
            } finally {
              setBusy(false);
            }
          }}
        >
          {busy ? t.loading : t.gtKeyMake}
        </button>
      ) : (
        <>
          <p>{t.gtKeyPaste}</p>
          <pre className="command">{key}</pre>
          <p className="tiny">
            <button
              type="button"
              className="secondary small"
              onClick={() =>
                navigator.clipboard
                  ?.writeText(key)
                  .then(() => setCopied(true))
                  .catch(() => {})
              }
            >
              {copied ? t.gtCopied : t.gtCopy}
            </button>{' '}
            {page && (
              <a href={page} target="_blank" rel="noreferrer">
                {t.gtKeyOpen}
              </a>
            )}{' '}
            <span className="muted">
              {url.includes('github.com') ? t.gtKeyGithub : t.gtKeyOther}
            </span>
          </p>
        </>
      )}
    </div>
  );
}
