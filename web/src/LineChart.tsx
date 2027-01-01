import { useEffect, useRef, useState } from 'react';
import { nearest, segments, type ChartPoint } from './chart';

const H = 150;
const PAD = { left: 58, right: 12, top: 10, bottom: 22 };

// One measure over time. The pointer or the arrow keys read any point; the
// page offers the same numbers as a table.
export function LineChart({
  title,
  points,
  from,
  to,
  interval,
  max,
  format,
  time,
  empty,
}: {
  title: string;
  points: ChartPoint[];
  from: number;
  to: number;
  interval: number; // seconds between points
  max: number;
  format: (n: number) => string;
  time: (at: number) => string;
  empty: string;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(600);
  const [index, setIndex] = useState<number | null>(null);
  useEffect(() => {
    const observer = new ResizeObserver(([e]) => setWidth(Math.max(240, e.contentRect.width)));
    observer.observe(box.current!);
    return () => observer.disconnect();
  }, []);
  const x = (at: number) => PAD.left + ((at - from) / (to - from)) * (width - PAD.left - PAD.right);
  const y = (v: number) => PAD.top + (1 - Math.min(v / max, 1)) * (H - PAD.top - PAD.bottom);
  const lines = segments(points, interval);
  const known = points.filter((p) => p.value !== null);
  const latest = known.at(-1);
  const selected = index !== null ? known[Math.min(index, known.length - 1)] : undefined;
  const ticks = width > 480 ? [0, 0.25, 0.5, 0.75, 1] : [0, 0.5, 1];
  const path = (line: ChartPoint[]) =>
    line
      .map((p, i) => (i ? 'L' : 'M') + x(p.at).toFixed(1) + ' ' + y(p.value!).toFixed(1))
      .join('');
  return (
    <figure className="chart">
      <figcaption>
        <span>{title}</span>
        <strong>{latest ? format(latest.value!) : '—'}</strong>
      </figcaption>
      <div className="chart-box" ref={box}>
        <svg
          width={width}
          height={H}
          role="img"
          aria-label={title}
          tabIndex={known.length ? 0 : -1}
          onPointerMove={(e) => {
            if (!known.length) return;
            const left = e.currentTarget.getBoundingClientRect().left;
            const ratio = (e.clientX - left - PAD.left) / (width - PAD.left - PAD.right);
            setIndex(nearest(known, from + ratio * (to - from)));
          }}
          onPointerLeave={() => setIndex(null)}
          onBlur={() => setIndex(null)}
          onKeyDown={(e) => {
            const step = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0;
            if (!step || !known.length) return;
            e.preventDefault();
            setIndex((i) =>
              Math.max(
                0,
                Math.min(known.length - 1, (i ?? known.length - 1) + (i === null ? 0 : step)),
              ),
            );
          }}
        >
          {[0, 0.5, 1].map((r) => (
            <g key={r}>
              <line
                className="chart-grid"
                x1={PAD.left}
                x2={width - PAD.right}
                y1={y(max * r)}
                y2={y(max * r)}
              />
              <text className="chart-text" x={PAD.left - 8} y={y(max * r) + 4} textAnchor="end">
                {known.length > 0 && format(max * r)}
              </text>
            </g>
          ))}
          {ticks.map((r) => (
            <text
              key={r}
              className="chart-text"
              x={x(from + r * (to - from))}
              y={H - 5}
              textAnchor={r === 0 ? 'start' : r === 1 ? 'end' : 'middle'}
            >
              {time(from + r * (to - from))}
            </text>
          ))}
          {lines.map((line) =>
            line.length === 1 ? (
              <circle
                key={line[0].at}
                className="chart-dot"
                cx={x(line[0].at)}
                cy={y(line[0].value!)}
                r={2.5}
              />
            ) : (
              <g key={line[0].at}>
                <path
                  className="chart-area"
                  d={
                    path(line) +
                    `L${x(line.at(-1)!.at).toFixed(1)} ${y(0)}L${x(line[0].at).toFixed(1)} ${y(0)}Z`
                  }
                />
                <path className="chart-line" d={path(line)} />
              </g>
            ),
          )}
          {selected && (
            <g>
              <line
                className="chart-cross"
                x1={x(selected.at)}
                x2={x(selected.at)}
                y1={PAD.top}
                y2={H - PAD.bottom}
              />
              <circle
                className="chart-dot ring"
                cx={x(selected.at)}
                cy={y(selected.value!)}
                r={4.5}
              />
            </g>
          )}
        </svg>
        {!known.length && <p className="chart-empty muted">{empty}</p>}
        {selected && (
          <div
            className="chart-tip"
            role="status"
            style={{
              left: Math.max(60, Math.min(width - 60, x(selected.at))),
            }}
          >
            <strong>{format(selected.value!)}</strong>
            <small>{time(selected.at)}</small>
          </div>
        )}
      </div>
    </figure>
  );
}
