import type { Inventory } from './types.ts';

export function summarize(data: Inventory, sizes: Record<string, number> | null) {
  const total = (list: { size: number }[]) => list.reduce((sum, i) => sum + i.size, 0);
  return {
    imageBytes: total(data.images),
    unusedImageBytes: total(data.images.filter((i) => !i.usedBy.length)),
    volumeBytes: sizes ? data.volumes.reduce((sum, v) => sum + (sizes[v.name] || 0), 0) : 0,
  };
}
