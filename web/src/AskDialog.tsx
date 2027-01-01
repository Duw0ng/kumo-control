import { useEffect, useState, type ReactNode } from 'react';
import { useDialogFocus } from './useDialogFocus';
import { copy, type Language } from './i18n';

interface Field {
  name: string;
  label: string;
  type: 'password' | 'file';
  complete?: string;
  minLength?: number;
}

// A question that must be answered before acting. run returns the error to
// show, or '' when it is done.
export function AskDialog({
  title,
  children,
  fields = [],
  action,
  lang,
  run,
  onClose,
}: {
  title: string;
  children: ReactNode;
  fields?: Field[];
  action?: string;
  lang: Language;
  run?: (values: Record<string, string>, file: File | null) => Promise<string>;
  onClose: () => void;
}) {
  const t = copy[lang];
  const [values, setValues] = useState<Record<string, string>>({});
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useDialogFocus(title);
  useEffect(() => {
    const key = (e: KeyboardEvent) => e.key === 'Escape' && !busy && onClose();
    document.addEventListener('keydown', key);
    return () => document.removeEventListener('keydown', key);
  }, [busy, onClose]);
  return (
    <div className="overlay" role="presentation">
      <section className="modal narrow" role="dialog" aria-modal="true" aria-labelledby="ask-title">
        <div className="modal-title">
          <h2 id="ask-title">{title}</h2>
          <button className="icon-button" disabled={busy} aria-label={t.close} onClick={onClose}>
            ×
          </button>
        </div>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            if (!run) return onClose();
            setBusy(true);
            setError('');
            const failure = await run(values, file);
            setBusy(false);
            if (failure) setError(failure);
          }}
        >
          {children}
          {fields.map((f) => (
            <label key={f.name}>
              {f.label}
              {f.type === 'file' ? (
                <input
                  type="file"
                  required
                  accept=".kumocfg"
                  onChange={(e) => setFile(e.target.files?.[0] || null)}
                />
              ) : (
                <input
                  type="password"
                  required
                  minLength={f.minLength}
                  autoComplete={f.complete || 'off'}
                  value={values[f.name] || ''}
                  onChange={(e) => setValues((v) => ({ ...v, [f.name]: e.target.value }))}
                />
              )}
            </label>
          ))}
          {error && (
            <div className="alert" role="alert">
              {error}
            </div>
          )}
          <div className="modal-footer">
            <button type="button" className="secondary" disabled={busy} onClick={onClose}>
              {run ? t.cancel : t.close}
            </button>
            {run && (
              <button className="primary" disabled={busy}>
                {busy ? t.loading : action || t.confirm}
              </button>
            )}
          </div>
        </form>
      </section>
    </div>
  );
}
