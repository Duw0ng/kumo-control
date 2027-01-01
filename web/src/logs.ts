export interface LogLine {
  id: number;
  at: string; // as sent by Docker, or empty
  text: string;
}
// Colors and cursor movements mean nothing outside a terminal.
const escapes =
  /\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[@-_]|[\x00-\x08\x0b-\x1f\x7f]/g;
const stamped = /^(\d{4}-\d\d-\d\dT[\d:.]+Z) ?(.*)$/s;

// LogBuffer turns a stream of text into complete lines and keeps the newest.
export class LogBuffer {
  lines: LogLine[] = [];
  dropped = false;
  total = 0; // every line ever added, also those no longer kept
  private rest = '';
  private last = '';
  private repeated = false;
  private readonly max: number;
  constructor(max = 5000) {
    this.max = max;
  }
  push(chunk: string) {
    const parts = (this.rest + chunk).split('\n');
    this.rest = parts.pop()!;
    if (this.rest.length > 65536) {
      parts.push(this.rest); // a program that never ends its line
      this.rest = '';
    }
    for (const part of parts) this.add(part);
    if (this.lines.length > this.max) {
      this.lines = this.lines.slice(-this.max);
      this.dropped = true;
    }
  }
  // Call when the source starts again: it may repeat lines already shown.
  restarted() {
    this.rest = '';
    this.repeated = this.last !== '';
  }
  private add(raw: string) {
    const match = stamped.exec(raw);
    const at = match ? match[1] : '';
    if (this.repeated && at) {
      if (at <= this.last) return;
      this.repeated = false;
    }
    if (at) this.last = at;
    const body = (match ? match[2] : raw).replace(/\r+$/, '');
    // A carriage return redraws the line; keep what would remain visible.
    const text = body.slice(body.lastIndexOf('\r') + 1).replace(escapes, '');
    this.lines.push({ id: this.total++, at, text });
  }
}
export function filterLines(lines: LogLine[], query: string): LogLine[] {
  const q = query.trim().toLowerCase();
  return q ? lines.filter((l) => l.text.toLowerCase().includes(q)) : lines;
}
export function clock(at: string): string {
  const d = new Date(at);
  return at && !isNaN(d.getTime()) ? d.toLocaleTimeString('en-GB') : '';
}
