import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { openLive, type LiveStatus } from './live';
import { clock, filterLines, LogBuffer, type LogLine } from './logs';
import { copy, type Language } from './i18n';

export interface LogTarget {
  server: string;
  id: string;
  name: string;
  demo?: string; // simulated text; no connection is made
}

export function LogsDialog({
  target,
  lang,
  onClose,
}: {
  target: LogTarget;
  lang: Language;
  onClose: () => void;
}) {
  const t = copy[lang];
  const [lines, setLines] = useState<LogLine[]>([]);
  const [dropped, setDropped] = useState(false);
  const [status, setStatus] = useState<LiveStatus>('connecting');
  const [detail, setDetail] = useState('');
  const [waiting, setWaiting] = useState(false);
  const [paused, setPaused] = useState(false);
  const [unseen, setUnseen] = useState(0);
  const [query, setQuery] = useState('');
  const [full, setFull] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const output = useRef<HTMLDivElement>(null);
  const atEnd = useRef(true);
  const shown = useRef(0); // lines already drawn
  const buffer = useRef<LogBuffer | null>(null);
  buffer.current ??= new LogBuffer();
  const hold = useRef(false);
  hold.current = paused;
  const language = useRef(lang);
  language.current = lang;

  useEffect(() => {
    const store = buffer.current!;
    if (target.demo !== undefined) {
      store.push(target.demo + '\n');
      setLines(store.lines);
      setStatus('ended');
      return;
    }
    let decoder = new TextDecoder();
    let dirty = false;
    // Draw a few times per second however fast the program writes.
    const timer = setInterval(() => {
      if (!dirty) return;
      dirty = false;
      if (hold.current) return setUnseen(store.total - shown.current);
      shown.current = store.total;
      setLines([...store.lines]);
      setDropped(store.dropped);
    }, 250);
    const stop = openLive(
      '/servers/' + encodeURIComponent(target.server) + '/containers/' + target.id + '/logs/stream',
      () => language.current,
      {
        status: (s, text) => {
          setStatus(s);
          setDetail(text);
          setWaiting(false);
        },
        open: () => {
          decoder = new TextDecoder();
          store.restarted();
        },
        message: (m) => {
          setWaiting(m.type === 'waiting');
          if (m.type === 'resumed') store.restarted();
        },
        bytes: (data) => {
          store.push(decoder.decode(data, { stream: true }));
          dirty = true;
        },
      },
    );
    return () => {
      clearInterval(timer);
      stop();
    };
  }, [target.server, target.id, target.demo, attempt]);

  useLayoutEffect(() => {
    // Follow the end, unless the reader scrolled up.
    if (output.current && atEnd.current) output.current.scrollTop = output.current.scrollHeight;
  }, [lines, query, full]);

  const visible = filterLines(lines, query);
  const togglePause = () => {
    if (paused) {
      const store = buffer.current!;
      shown.current = store.total;
      atEnd.current = true;
      setLines([...store.lines]);
      setDropped(store.dropped);
      setUnseen(0);
    }
    setPaused(!paused);
  };
  const live = target.demo === undefined;
  const state = !live
    ? t.demo
    : paused
      ? t.logPaused + (unseen ? ' · ' + unseen + ' ' + t.logUnseen : '')
      : waiting
        ? t.logWaiting
        : status === 'live'
          ? t.logLive
          : status === 'connecting'
            ? t.terminalConnecting
            : status === 'retrying'
              ? detail + ' ' + t.liveRetrying
              : detail;
  return (
    <div className="overlay">
      <section
        className={'modal logs-modal log-view' + (full ? ' full' : '')}
        role="dialog"
        aria-modal="true"
        aria-labelledby="logs-title"
      >
        <div className="modal-title">
          <h2 id="logs-title">
            {t.logTitle} · {target.name}
          </h2>
          <div className="action-row">
            <button className="secondary" aria-pressed={full} onClick={() => setFull(!full)}>
              {full ? t.terminalSmaller : t.terminalLarger}
            </button>
            <button className="icon-button" onClick={onClose} aria-label={t.close}>
              ×
            </button>
          </div>
        </div>
        <p className="muted tiny">{t.logHelp}</p>
        <input
          className="log-filter"
          aria-label={t.logFilter}
          placeholder={t.logFilter}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
        <div
          className="log-output"
          ref={output}
          tabIndex={0}
          onScroll={(e) => {
            const el = e.currentTarget;
            atEnd.current = el.scrollHeight - el.scrollTop - el.clientHeight < 30;
          }}
        >
          {dropped && <div className="muted">{t.logDropped}</div>}
          {visible.map((l) => (
            <div key={l.id}>
              {l.at && <time title={l.at}>{clock(l.at)}</time>}
              {l.text || ' '}
            </div>
          ))}
          {!visible.length && (
            <div className="muted">{lines.length ? t.noResults : t.emptyLogs}</div>
          )}
        </div>
        <div className="terminal-status">
          <span role="status">
            {live && status === 'live' && !paused && !waiting && <span className="live-dot" />}
            {state}
          </span>
          {live && status === 'ended' && (
            <button className="secondary" onClick={() => setAttempt((n) => n + 1)}>
              ↻ {t.terminalReconnect}
            </button>
          )}
          {live && (
            <button className="secondary" aria-pressed={paused} onClick={togglePause}>
              {paused ? t.logResume : t.logPause}
            </button>
          )}
          <button className="primary" onClick={onClose}>
            {t.close}
          </button>
        </div>
      </section>
    </div>
  );
}
