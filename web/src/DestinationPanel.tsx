import { useState } from 'react';
import type { BackupList, Destination } from './types';
import { api } from './api';
import { describeCode } from './api-errors';
import { AskDialog } from './AskDialog';
import { formatBytes } from './usage';
import { copy, type Language } from './i18n';

const empty: Destination = {
  kind: 'folder',
  folder: '',
  endpoint: '',
  region: '',
  bucket: '',
  prefix: 'kumo',
  accessKey: '',
  secretKey: '',
};

// Another place for the same encrypted files: a second disk or a bucket.
export function DestinationPanel({
  data,
  admin,
  act,
  lang,
}: {
  data: BackupList;
  admin: boolean;
  act: (work: () => Promise<unknown>, done?: string) => Promise<string>;
  lang: Language;
}) {
  const t = copy[lang];
  const [ask, setAsk] = useState<'set' | 'remove' | null>(null);
  const [form, setForm] = useState(empty);
  const now = data.destination;
  const good = data.backups.filter((b) => b.status === 'ok');
  const sent = good.filter((b) => b.offsite).length;
  const going = good.find((b) => b.id === data.sending.backup);
  const field = (name: keyof Destination, label: string, hint = '', required = true) => (
    <label>
      {label}
      <input
        required={required}
        type={name === 'secretKey' ? 'password' : 'text'}
        autoComplete="off"
        spellCheck={false}
        placeholder={hint}
        value={form[name] || ''}
        onChange={(e) => setForm({ ...form, [name]: e.target.value })}
      />
    </label>
  );
  const run = async (work: () => Promise<unknown>, done: string) => {
    const failure = await act(work, done);
    if (!failure) setAsk(null);
    return failure;
  };
  return (
    <section className="panel" aria-label={t.dsTitle}>
      <div className="panel-head">
        <div>
          <h2>{t.dsTitle}</h2>
          <p className="muted tiny">
            {now ? (
              <>
                {now.kind === 'folder' ? t.dsFolder : t.dsBucket}{' '}
                <span className="mono">
                  {now.folder || (now.bucket && `${now.bucket}/${now.prefix || ''}`)}
                </span>
              </>
            ) : (
              t.dsNone
            )}
          </p>
        </div>
        {admin && (
          <div className="action-row">
            {now && (
              <button className="secondary" onClick={() => setAsk('remove')}>
                {t.dsRemove}
              </button>
            )}
            <button
              className={now ? 'secondary' : 'primary'}
              disabled={!data.available}
              onClick={() => {
                setForm({ ...empty, ...now, secretKey: '' });
                setAsk('set');
              }}
            >
              {now ? t.dsChange : t.dsSet}
            </button>
          </div>
        )}
      </div>
      {now && (
        <p className="monitor-note">
          <span className={'pill ' + (sent === good.length ? 'ok' : 'neutral')}>
            {sent} / {good.length}
          </span>{' '}
          {t.dsThere}
          {going && (
            <>
              {' '}
              · {t.dsSending} <b>{going.container}</b> {formatBytes(data.sending.sent)} /{' '}
              {formatBytes(going.size)}
            </>
          )}
        </p>
      )}
      {data.sending.error && (
        <div className="alert" role="alert">
          {t.dsFailed} {describeCode(data.sending.error, lang)}
        </div>
      )}
      {ask === 'set' && (
        <AskDialog
          title={t.dsTitle}
          action={t.dsSave}
          lang={lang}
          onClose={() => setAsk(null)}
          fields={[
            {
              name: 'password',
              label: t.password,
              type: 'password',
              complete: 'current-password',
            },
          ]}
          run={(v) => run(() => api.setDestination(form, v.password || ''), t.dsSaved)}
        >
          <p>{t.dsHelp}</p>
          {(['folder', 's3'] as const).map((kind) => (
            <label className="checkbox-row" key={kind}>
              <input
                type="radio"
                name="kind"
                checked={form.kind === kind}
                onChange={() => setForm({ ...form, kind })}
              />
              <span>
                <b>{kind === 'folder' ? t.dsFolder : t.dsBucket}</b>
                <small className="muted block">
                  {kind === 'folder' ? t.dsFolderHelp : t.dsBucketHelp}
                </small>
              </span>
            </label>
          ))}
          {form.kind === 'folder' ? (
            field('folder', t.dsPath, 'D:\\Copias Kumo')
          ) : (
            <>
              {field('endpoint', t.dsEndpoint, 'https://….r2.cloudflarestorage.com')}
              {field('bucket', t.dsName)}
              {field('prefix', t.dsPrefix, '', false)}
              {field('region', t.dsRegion, 'auto', false)}
              {field('accessKey', t.dsKey)}
              {field(
                'secretKey',
                t.dsSecret,
                now?.kind === 's3' ? t.dsKeep : '',
                now?.kind !== 's3',
              )}
              <p className="muted tiny">{t.dsKeyHelp}</p>
            </>
          )}
        </AskDialog>
      )}
      {ask === 'remove' && (
        <AskDialog
          title={t.dsRemove}
          action={t.dsRemove}
          lang={lang}
          onClose={() => setAsk(null)}
          run={() => run(() => api.setDestination(null), '')}
        >
          <p>{t.dsRemoveHelp}</p>
        </AskDialog>
      )}
    </section>
  );
}
