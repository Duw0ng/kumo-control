import { useEffect, useState } from 'react';
import type { Container, ContainerDetails } from './types';
import { adviceFor, inBatches, needsAttention } from './projects';
import { AdviceList } from './AdviceList';
import { copy, type Language } from './i18n';

export interface ProjectView {
  server: string;
  project: string; // empty for containers created outside Compose
  containers: Container[];
}
type Entry = { data?: ContainerDetails; error?: string };

export function ProjectDialog({
  view,
  lang,
  load,
  onDetails,
  onClose,
}: {
  view: ProjectView;
  lang: Language;
  load: (c: Container) => Promise<Entry>;
  onDetails: (c: Container) => void;
  onClose: () => void;
}) {
  const t = copy[lang];
  const [entries, setEntries] = useState<Record<string, Entry>>({});
  useEffect(() => {
    let active = true;
    setEntries({});
    // The server allows a few remote reads at a time; leave room for others.
    void inBatches(view.containers, 3, async (c) => {
      if (!active) return;
      const entry = await load(c);
      if (active) setEntries((old) => ({ ...old, [c.id]: entry }));
    });
    return () => {
      active = false;
    };
  }, [view]);
  const done = Object.values(entries);
  const attention = done.filter((e) => e.data && needsAttention(adviceFor(e.data))).length;
  const failed = done.filter((e) => e.error).length;
  const loading = done.length < view.containers.length;
  const files = [...new Set(done.flatMap((e) => e.data?.composeFiles || []))];
  return (
    <div className="overlay">
      <section
        className="modal logs-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="project-title"
      >
        <div className="modal-title">
          <h2 id="project-title">
            {t.review} · {view.project || t.standalone}
          </h2>
          <button className="icon-button" onClick={onClose} aria-label={t.close}>
            ×
          </button>
        </div>
        <p className="muted tiny" role="status">
          {loading
            ? t.loading + ' ' + done.length + '/' + view.containers.length
            : (attention ? attention + ' ' + t.reviewAttention : t.reviewClear) +
              (failed ? ' · ' + failed + ' ' + t.reviewFailed : '')}
        </p>
        {files.map((f) => (
          <p className="mono tiny muted" key={f}>
            {f}
          </p>
        ))}
        <div className="details-body" tabIndex={0}>
          {view.containers.map((c) => {
            const entry = entries[c.id];
            const advice = entry?.data ? adviceFor(entry.data) : [];
            return (
              <article className="review-item" key={c.id}>
                <div className="review-head">
                  <strong>
                    {(entry?.data?.protected ?? c.protected) && (
                      <span role="img" aria-label={t.protected} title={t.protected}>
                        🔒{' '}
                      </span>
                    )}
                    {c.name}
                  </strong>
                  <button className="small accent-text" onClick={() => onDetails(c)}>
                    {t.details}
                  </button>
                </div>
                {!entry ? (
                  <p className="muted tiny">{t.loading}</p>
                ) : entry.error ? (
                  <div className="alert">{entry.error}</div>
                ) : advice.length === 0 ? (
                  <p className="muted tiny">✓ {t.reviewNothing}</p>
                ) : (
                  <AdviceList advice={advice} lang={lang} />
                )}
              </article>
            );
          })}
        </div>
        <div className="modal-footer">
          <button className="primary" onClick={onClose}>
            {t.close}
          </button>
        </div>
      </section>
    </div>
  );
}
