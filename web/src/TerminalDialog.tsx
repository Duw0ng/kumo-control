import { useEffect, useRef, useState } from 'react';
import type { Terminal } from '@xterm/xterm';
import '@xterm/xterm/css/xterm.css';
import { describeCode } from './api-errors';
import { closeReason, terminalTabHash, terminalUrl } from './terminal';
import { copy, type Language } from './i18n';

export interface TerminalTarget {
  server: string;
  serverName: string;
  container?: string;
  containerName?: string;
}

// The strict style policy only accepts <style> elements that carry the nonce of
// this page. The terminal library creates its own, so tag them while it is open.
function allowTerminalStyles(): () => void {
  const nonce =
    document.querySelector<HTMLMetaElement>('meta[name="kumo-style-nonce"]')?.content || '';
  const original = document.createElement;
  document.createElement = function (
    this: Document,
    tag: string,
    options?: ElementCreationOptions,
  ) {
    const element = original.call(this, tag, options);
    if (nonce && tag.toLowerCase() === 'style') element.setAttribute('nonce', nonce);
    return element;
  } as typeof document.createElement;
  return () => {
    document.createElement = original;
  };
}

// Shared by the dialog and by the terminal in its own tab.
export function TerminalView({
  target,
  lang,
  onClose,
  onReconnect,
}: {
  target: TerminalTarget;
  lang: Language;
  onClose?: () => void; // absent in its own tab, where the browser closes it
  onReconnect?: () => void;
}) {
  const t = copy[lang];
  const host = useRef<HTMLDivElement>(null);
  const screen = useRef<Terminal | null>(null);
  const [status, setStatus] = useState<'connecting' | 'ready' | 'closed'>('connecting');
  const [detail, setDetail] = useState('');
  const [attempt, setAttempt] = useState(0);
  const [full, setFull] = useState(false);
  const [used, setUsed] = useState(false);
  const language = useRef(lang);
  language.current = lang;

  // Ctrl+W and F5 are easy to hit out of habit in a shell. Ask before losing it.
  const busy = status === 'ready' && used;
  useEffect(() => {
    if (!busy) return;
    const ask = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', ask);
    return () => window.removeEventListener('beforeunload', ask);
  }, [busy]);
  const openTab = () => {
    window.open('/' + terminalTabHash(target.server, target.container), '_blank', 'noopener');
    // The tab is a new session. Keep this one if something may be running in it.
    if (!busy) onClose?.();
  };

  useEffect(() => {
    let disposed = false;
    let explained = false;
    let socket: WebSocket | null = null;
    let term: Terminal | null = null;
    let observer: ResizeObserver | null = null;
    const restoreStyles = allowTerminalStyles();
    setStatus('connecting');
    setDetail('');
    setUsed(false);
    const finish = (text: string) => {
      if (disposed) return;
      if (!explained) setDetail(text);
      explained = true;
      setStatus('closed');
      if (term) term.options.disableStdin = true;
    };
    void (async () => {
      const [{ Terminal }, { FitAddon }] = await Promise.all([
        import('@xterm/xterm'),
        import('@xterm/addon-fit'),
      ]);
      if (disposed || !host.current) return;
      const terminal = new Terminal({
        fontSize: 13,
        fontFamily: 'ui-monospace, "Cascadia Mono", Consolas, monospace',
        cursorBlink: true,
        scrollback: 5000,
        theme: { background: '#0b1018', foreground: '#e6edf5' },
        // A hostile host must not be able to open pages from printed text.
        linkHandler: { activate: () => {} },
      });
      term = terminal;
      screen.current = terminal;
      const fit = new FitAddon();
      terminal.loadAddon(fit);
      terminal.open(host.current);
      fit.fit();
      const ws = new WebSocket(
        terminalUrl(target.server, terminal.cols, terminal.rows, target.container),
      );
      socket = ws;
      ws.binaryType = 'arraybuffer';
      const encoder = new TextEncoder();
      const send = (data: Uint8Array<ArrayBuffer>) => {
        // Stay well below the server's frame limit when pasting.
        for (let i = 0; i < data.length && ws.readyState === WebSocket.OPEN; i += 16384)
          ws.send(data.slice(i, i + 16384));
      };
      terminal.onData((text) => {
        // Automatic replies to the shell start with ESC; they are not typing.
        if (!text.startsWith('\x1b')) setUsed(true);
        send(encoder.encode(text));
      });
      terminal.onBinary((text) => send(Uint8Array.from(text, (c) => c.charCodeAt(0))));
      terminal.onResize(({ cols, rows }) => {
        if (ws.readyState === WebSocket.OPEN)
          ws.send(JSON.stringify({ type: 'resize', cols, rows }));
      });
      // Ctrl+V pastes and Ctrl+C copies when text is selected, as on Windows.
      // Without a selection Ctrl+C still interrupts the running program.
      terminal.attachCustomKeyEventHandler((e) => {
        if (e.type !== 'keydown' || !(e.ctrlKey || e.metaKey) || e.altKey) return true;
        const key = e.key.toLowerCase();
        if (key === 'v') return false;
        if (key === 'c' && terminal.hasSelection()) {
          e.preventDefault();
          void navigator.clipboard?.writeText(terminal.getSelection()).catch(() => {});
          terminal.clearSelection();
          return false;
        }
        return true;
      });
      ws.onmessage = (event) => {
        if (typeof event.data !== 'string') {
          terminal.write(new Uint8Array(event.data as ArrayBuffer));
          return;
        }
        const message = JSON.parse(event.data);
        if (message.type === 'ready') {
          setStatus('ready');
          terminal.focus();
        } else if (message.type === 'error') {
          finish(describeCode(message.code, language.current, message.message));
        } else if (message.type === 'closed') {
          finish(closeReason(message.reason, language.current));
        }
      };
      ws.onclose = () => finish(closeReason('disconnected', language.current));
      observer = new ResizeObserver(() => fit.fit());
      observer.observe(host.current);
    })().catch(() => finish(closeReason('disconnected', language.current)));
    return () => {
      disposed = true;
      observer?.disconnect();
      socket?.close();
      term?.dispose();
      restoreStyles();
    };
  }, [target.server, target.container, attempt]);

  return (
    <section
      className={'terminal-view' + (onClose ? ' modal terminal-modal' : '') + (full ? ' full' : '')}
      {...(onClose ? { role: 'dialog', 'aria-modal': true } : {})}
      aria-labelledby="terminal-title"
    >
      <div className="modal-title">
        <h2 id="terminal-title">
          {t.terminal} · {target.containerName || target.serverName}
        </h2>
        {onClose && (
          <div className="action-row">
            <button className="secondary" onClick={openTab} title={t.terminalTabHelp}>
              ↗ {t.terminalTab}
            </button>
            <button
              className="secondary"
              aria-pressed={full}
              onClick={() => {
                setFull(!full);
                screen.current?.focus();
              }}
            >
              {full ? t.terminalSmaller : t.terminalLarger}
            </button>
            <button className="icon-button" onClick={onClose} aria-label={t.close}>
              ×
            </button>
          </div>
        )}
      </div>
      <p className="muted tiny">
        {target.container ? t.terminalContainerHelp : t.terminalServerHelp} {t.terminalKeys}
      </p>
      <div className="terminal-host" ref={host} />
      <div className="terminal-status" role="status">
        <span>
          {status === 'connecting'
            ? t.terminalConnecting
            : status === 'ready'
              ? t.terminalOpen
              : detail}
        </span>
        {status === 'closed' && (
          <button className="secondary" onClick={onReconnect || (() => setAttempt((n) => n + 1))}>
            ↻ {t.terminalReconnect}
          </button>
        )}
        {onClose && (
          <button className="primary" onClick={onClose}>
            {t.close}
          </button>
        )}
      </div>
    </section>
  );
}

export function TerminalDialog(props: {
  target: TerminalTarget;
  lang: Language;
  onClose: () => void;
}) {
  return (
    <div className="overlay">
      <TerminalView {...props} />
    </div>
  );
}

export function TerminalPermissionDialog({
  serverName,
  lang,
  onGrant,
  onClose,
}: {
  serverName: string;
  lang: Language;
  onGrant: (password: string) => Promise<string>; // resolves to an error text, or ''
  onClose: () => void;
}) {
  const t = copy[lang];
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  return (
    <div className="overlay">
      <form
        className="modal narrow"
        role="dialog"
        aria-modal="true"
        aria-labelledby="permission-title"
        onSubmit={async (e) => {
          e.preventDefault();
          setBusy(true);
          const message = await onGrant(password);
          setPassword('');
          setError(message);
          setBusy(false);
        }}
      >
        <h2 id="permission-title">
          {t.terminalEnable} · {serverName}
        </h2>
        <p className="muted">{t.terminalWarning}</p>
        {error && (
          <div className="alert" role="alert">
            {error}
          </div>
        )}
        <label className="permission-field">
          {t.terminalPassword}
          <input
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>
        <div className="modal-footer">
          <button type="button" className="secondary" disabled={busy} onClick={onClose}>
            {t.cancel}
          </button>
          <button className="primary" disabled={busy || !password}>
            {t.terminalEnable}
          </button>
        </div>
      </form>
    </div>
  );
}
