export interface ChartPoint {
  at: number; // milliseconds
  value: number | null;
}

// Joins neighbours only. A missing value or a hole in time breaks the line:
// drawing across it would invent measurements.
export function segments(points: ChartPoint[], interval: number): ChartPoint[][] {
  const out: ChartPoint[][] = [];
  let current: ChartPoint[] = [];
  let last = -Infinity;
  for (const p of points) {
    if (p.value === null || p.at - last > interval * 1500) {
      if (current.length) out.push(current);
      current = [];
    }
    if (p.value !== null) {
      current.push(p);
      last = p.at;
    }
  }
  if (current.length) out.push(current);
  return out;
}

// A round top for the scale, at least a little above the data.
export function niceMax(values: number[], base = 10): number {
  const top = Math.max(0, ...values);
  if (top === 0) return 1;
  const unit = base ** Math.floor(Math.log(top) / Math.log(base));
  for (const step of [1, 2, 4, 5, 8, base]) if (step * unit >= top) return step * unit;
  return base * unit;
}

// The point nearest to a moment, for the crosshair.
export function nearest(points: ChartPoint[], at: number): number {
  let best = 0;
  points.forEach((p, i) => {
    if (Math.abs(p.at - at) < Math.abs(points[best].at - at)) best = i;
  });
  return best;
}
