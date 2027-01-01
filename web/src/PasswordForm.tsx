import { useState, type FormEvent } from 'react';
import { api } from './api';
import { formatApiError } from './api-errors';
import { copy, type Language } from './i18n';

export function PasswordForm({ lang, onDone }: { lang: Language; onDone: () => void }) {
  const t = copy[lang];
  const [old, setOld] = useState('');
  const [next, setNext] = useState('');
  const [again, setAgain] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (next !== again) return setError(t.acMismatch);
    setBusy(true);
    setError('');
    try {
      await api.changePassword(old, next);
      setOld('');
      setNext('');
      setAgain('');
      onDone();
    } catch (e) {
      setError(formatApiError(e, lang));
    } finally {
      setBusy(false);
    }
  };
  const field = (label: string, value: string, set: (v: string) => void, complete: string) => (
    <label>
      {label}
      <input
        type="password"
        required
        autoComplete={complete}
        value={value}
        onChange={(e) => set(e.target.value)}
      />
    </label>
  );
  return (
    <form onSubmit={submit} className="account-form">
      {field(t.acCurrent, old, setOld, 'current-password')}
      {field(t.acNew, next, setNext, 'new-password')}
      {field(t.acRepeat, again, setAgain, 'new-password')}
      <p className="muted tiny">{t.acPasswordHelp}</p>
      {error && (
        <div className="alert" role="alert">
          {error}
        </div>
      )}
      <button className="primary" disabled={busy}>
        {busy ? t.loading : t.acChange}
      </button>
    </form>
  );
}
