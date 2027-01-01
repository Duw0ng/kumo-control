import { useState } from 'react';
import type { Container, PortRange } from './types';
import { copy, type Language } from './i18n';

function range(a: number, b: number) {
  return a === b ? String(a) : a + '-' + b;
}
function label(p: PortRange) {
  const inside = range(p.privateStart, p.privateEnd) + '/' + p.protocol;
  return p.publicStart ? range(p.publicStart, p.publicEnd) + ' → ' + inside : inside;
}
export function PortList({ container, lang }: { container: Container; lang: Language }) {
  const [expanded, setExpanded] = useState(false);
  const t = copy[lang],
    bindings = container.portBindings;
  const total = bindings?.length ?? container.ports.length,
    count = expanded ? total : 3;
  if (!total) return <span className="muted">—</span>;
  return (
    <div className="port-list">
      {bindings
        ? bindings.slice(0, count).map((p, i) => (
            <div className="port-binding" key={i}>
              <span className="mono">{label(p)}</span>
              {p.publicStart > 0 ? (
                <>
                  <small className="port-address">
                    {p.addresses.length ? p.addresses.join(', ') : t.portAddressUnknown}
                  </small>
                  {p.allInterfaces && (
                    <small className="port-exposure">{t.portAllInterfaces}</small>
                  )}
                </>
              ) : (
                <small>{t.portInternal}</small>
              )}
            </div>
          ))
        : container.ports.slice(0, count).map((p, i) => (
            <div className="mono port-binding" key={i}>
              {p}
            </div>
          ))}
      {total > 3 && (
        <button
          type="button"
          className="port-more"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? t.portLess : t.portMore + ' (' + (total - 3) + ')'}
        </button>
      )}
    </div>
  );
}
