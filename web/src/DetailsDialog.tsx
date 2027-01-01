import type { ContainerDetails } from './types';
import { adviceFor } from './projects';
import { AdviceList } from './AdviceList';
import { copy, type Language } from './i18n';

export interface DetailView {
  server: string;
  id: string;
  name: string;
  data: ContainerDetails | null;
  error: string;
}
export function DetailsDialog({
  view,
  lang,
  onProtect,
  onClose,
}: {
  view: DetailView;
  lang: Language;
  onProtect: (value: boolean) => void;
  onClose: () => void;
}) {
  const t = copy[lang];
  const d = view.data;
  const policies: Record<string, string> = {
    no: t.policyNo,
    always: t.policyAlways,
    'unless-stopped': t.policyUnless,
    'on-failure': t.policyFailure,
  };
  const found = d ? adviceFor(d) : [];
  return (
    <div className="overlay">
      <section
        className="modal logs-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="details-title"
      >
        <div className="modal-title">
          <h2 id="details-title">
            {t.details} · {view.name}
          </h2>
          <button className="icon-button" onClick={onClose} aria-label={t.close}>
            ×
          </button>
        </div>
        <p className="muted tiny">{t.detailsHelp}</p>
        {!d ? (
          <div className="empty" role="status">
            {view.error || t.loading}
          </div>
        ) : (
          <div className="details-body" tabIndex={0}>
            {found.length > 0 && <AdviceList advice={found} lang={lang} />}
            <dl className="facts">
              <dt>{t.image}</dt>
              <dd className="mono">{d.image}</dd>
              <dt>{t.state}</dt>
              <dd>
                {d.status}
                {d.health ? ' · ' + d.health : ''}
              </dd>
              <dt>{t.protection}</dt>
              <dd>
                {d.protected ? '🔒 ' + t.protectedYes : t.protectedNo}{' '}
                <button className="small" onClick={() => onProtect(!d.protected)}>
                  {d.protected ? t.unprotect : t.protect}
                </button>
              </dd>
              <dt>{t.stopTime}</dt>
              <dd>
                {d.stopTimeout === null
                  ? t.stopDefault
                  : d.stopTimeout < 0
                    ? t.stopForever
                    : d.stopTimeout + ' s'}
              </dd>
              <dt>{t.restartPolicy}</dt>
              <dd>{policies[d.restartPolicy] || d.restartPolicy}</dd>
              <dt>{t.project}</dt>
              <dd>
                {d.project ? d.project + (d.service ? ' / ' + d.service : '') : t.standalone}
                {d.composeFiles.map((f) => (
                  <small className="mono" key={f}>
                    {f}
                  </small>
                ))}
              </dd>
              <dt>{t.networks}</dt>
              <dd>
                {d.networks.length === 0
                  ? '—'
                  : d.networks.map((n) => (
                      <div className="mono" key={n.name}>
                        {n.name}
                        {n.ip ? ' · ' + n.ip : ''}
                      </div>
                    ))}
              </dd>
              <dt>{t.data}</dt>
              <dd>
                {d.mounts.length === 0
                  ? t.noData
                  : d.mounts.map((m) => (
                      <div className="mount" key={m.destination}>
                        <span className="mono">{m.destination}</span>
                        <small className="mono">
                          {m.type} · {m.type === 'volume' && m.name ? m.name : m.source || '—'}
                          {m.readOnly ? ' · ' + t.readOnlyMount : ''}
                        </small>
                      </div>
                    ))}
              </dd>
            </dl>
          </div>
        )}
        <div className="modal-footer">
          <button className="primary" onClick={onClose}>
            {t.close}
          </button>
        </div>
      </section>
    </div>
  );
}
