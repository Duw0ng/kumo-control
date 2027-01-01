import { useEffect, useState } from 'react';

export function usePreference<T extends string>(key: string, valid: T[], fallback: T) {
  const [v, set] = useState<T>(() => {
    try {
      const s = localStorage.getItem(key) as T;
      return valid.includes(s) ? s : fallback;
    } catch {
      return fallback;
    }
  });
  useEffect(() => {
    try {
      localStorage.setItem(key, v);
    } catch {}
  }, [key, v]);
  return [v, set] as const;
}
