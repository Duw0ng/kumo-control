import { useState } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

// Messages to a bot of the user. Telegram does not show the number of a
// conversation, so Kumo asks the bot who wrote to it.
export function TelegramPanel({
  name,
  lang,
  onChange,
}: {
  name: string; // of the conversation; empty: not connected
  lang: Language;
  onChange: (name: string) => void;
}) {
  const t = copy[lang];
  const [token, setToken] = useState('');
  const [chats, setChats] = useState<{ id: string; name: string }[] | null>(null);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const act = async (work: () => Promise<string>) => {
    setBusy(true);
    setError('');
    setMessage('');
    try {
      setMessage(await work());
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const save = (value: string, chat = '', who = '') =>
    act(async () => {
      onChange((await api.setTelegram(value, chat, who, lang)).telegram);
      setToken('');
      setChats(null);
      return value ? t.tgSaved : t.tgRemoved;
    });
  return (
    <div className="monitor-note telegram">
      <b>Telegram</b>{' '}
      <span className={'pill ' + (name ? 'green' : 'neutral')}>{name || t.disOff}</span>
      {name ? (
        <div className="action-row">
          <button
            className="secondary small"
            disabled={busy}
            onClick={() =>
              act(async () => {
                await api.testNotification('telegram');
                return t.tgSent;
              })
            }
          >
            {t.disTest}
          </button>
          <button className="secondary small" disabled={busy} onClick={() => void save('')}>
            {t.disRemove}
          </button>
        </div>
      ) : (
        <>
          <p className="muted tiny">{t.tgHelp}</p>
          <form
            className="filters"
            onSubmit={(e) => {
              e.preventDefault();
              void act(async () => {
                setChats(await api.telegramChats(token.trim()));
                return '';
              });
            }}
          >
            <input
              type="password"
              autoComplete="off"
              required
              aria-label={t.tgToken}
              placeholder={t.tgToken}
              value={token}
              onChange={(e) => {
                setToken(e.target.value);
                setChats(null);
              }}
            />
            <button className="secondary" disabled={busy || !token}>
              {t.tgFind}
            </button>
          </form>
          {chats?.length === 0 && <p className="warning-box">{t.tgNobody}</p>}
          {chats && chats.length > 0 && (
            <>
              <p className="muted tiny">{t.tgChoose}</p>
              <div className="action-row">
                {chats.map((c) => (
                  <button
                    key={c.id}
                    className="secondary small"
                    disabled={busy}
                    onClick={() => void save(token.trim(), c.id, c.name)}
                  >
                    {c.name || c.id}
                  </button>
                ))}
              </div>
            </>
          )}
        </>
      )}
      {message && (
        <p className="muted tiny" role="status">
          {message}
        </p>
      )}
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
    </div>
  );
}
