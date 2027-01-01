import { useEffect, useRef, useState } from 'react';
import { openLive, type LiveStatus } from './live';
import type { Language } from './i18n';
import type { UsageMap } from './usage';
import type { Metrics } from './types';

const HIDDEN_GRACE = 60000;

// Live usage of one server. It stops after a minute in a hidden tab, so a
// forgotten page does not keep asking the server.
export function useUsage(server: string, enabled: boolean, lang: Language) {
  const [usage, setUsage] = useState<UsageMap>({});
  const [metrics, setMetrics] = useState<Metrics | null>(null);
  const [status, setStatus] = useState<LiveStatus>('connecting');
  const [detail, setDetail] = useState('');
  const [visible, setVisible] = useState(!document.hidden);
  const language = useRef(lang);
  language.current = lang;
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const change = () => {
      clearTimeout(timer);
      if (document.hidden) timer = setTimeout(() => setVisible(false), HIDDEN_GRACE);
      else setVisible(true);
    };
    document.addEventListener('visibilitychange', change);
    return () => {
      clearTimeout(timer);
      document.removeEventListener('visibilitychange', change);
    };
  }, []);
  useEffect(() => {
    setUsage({});
    setMetrics(null);
    if (!enabled || !server || !visible) return;
    return openLive(
      '/servers/' + encodeURIComponent(server) + '/usage/stream',
      () => language.current,
      {
        status: (s, text) => {
          setStatus(s);
          setDetail(text);
          // Old numbers must not look current.
          if (s === 'live') return;
          setUsage({});
          setMetrics(null);
        },
        message: (m) => {
          if (m.type !== 'usage') return;
          setMetrics(m.metrics || null);
          setUsage(Object.fromEntries((m.containers || []).map((c) => [c.id, c])));
        },
      },
    );
  }, [server, enabled, visible]);
  return { usage, metrics, status, detail };
}
