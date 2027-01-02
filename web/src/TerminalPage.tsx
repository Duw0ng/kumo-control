import { useEffect, useState } from 'react';
import { api } from './api';
import { ApiError, formatApiError } from './api-errors';
import { TerminalView, type TerminalTarget } from './TerminalDialog';
import { usePreference } from './preferences';
import { copy, languages, preferred, type Language } from './i18n';

// A terminal alone in its own browser tab. The address holds only IDs; names
// are asked to the server, which also checks the session and the permission.
export function TerminalPage({ server, container }: { server: string; container?: string }) {
  const [lang] = usePreference<Language>('kumo-lang', languages, preferred());
  const [theme] = usePreference<'dark' | 'light'>('kumo-theme', ['dark', 'light'], 'dark');
  const t = copy[lang];
  const [target, setTarget] = useState<TerminalTarget | null>(null);
  const [error, setError] = useState('');
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    document.documentElement.lang = lang;
  }, [theme, lang]);
  useEffect(() => {
    let active = true;
    (async () => {
      const found = (await api.servers()).find((s) => s.id === server);
      if (!found) throw new ApiError(404, 'server_not_found', '');
      if (!found.terminal) throw new ApiError(403, 'terminal_disabled', '');
      const containerName = container ? (await api.inspect(server, container)).name : undefined;
      if (!active) return;
      document.title = (containerName || found.name) + ' · Kumo';
      setTarget({ server, serverName: found.name, container, containerName });
    })().catch((e) => {
      if (active) setError(formatApiError(e, lang));
    });
    return () => {
      active = false;
    };
  }, [server, container]);
  if (target)
    return (
      <main className="terminal-page">
        {/* Reloading checks the session again before connecting. */}
        <TerminalView target={target} lang={lang} onReconnect={() => location.reload()} />
      </main>
    );
  return (
    <main className="terminal-page">
      {error ? (
        <div className="terminal-page-notice">
          <div className="alert" role="alert">
            {error}
          </div>
          <div className="action-row">
            <button className="secondary" onClick={() => window.open('/', '_blank', 'noopener')}>
              {t.openKumo}
            </button>
            <button className="primary" onClick={() => location.reload()}>
              {t.retry}
            </button>
          </div>
        </div>
      ) : (
        <p className="muted terminal-page-notice" role="status">
          {t.loading}
        </p>
      )}
    </main>
  );
}
