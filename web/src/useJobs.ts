import { useEffect, useState } from 'react';
import { api } from './api';
import { mergeJobs } from './job-state';
import { formatApiError } from './api-errors';
import type { Language } from './i18n';
import type { Job } from './types';

export function useJobs(live: boolean, lang: Language) {
  const [jobs, setJobs] = useState<Job[]>([]);
  const [error, setError] = useState('');
  useEffect(() => {
    if (!live) {
      setJobs([]);
      setError('');
      return;
    }
    let active = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let request: AbortController | undefined;
    const poll = async () => {
      request = new AbortController();
      try {
        const incoming = await api.jobs(request.signal);
        if (active) {
          setJobs((previous) => mergeJobs(previous, incoming));
          setError('');
        }
      } catch (e) {
        if (active) setError(formatApiError(e, lang));
      } finally {
        if (active) timer = setTimeout(poll, 2000);
      }
    };
    void poll();
    return () => {
      active = false;
      request?.abort();
      if (timer !== undefined) clearTimeout(timer);
    };
  }, [live, lang]);
  function rememberJob(j: Job) {
    setJobs((previous) =>
      previous.some((p) => p.id === j.id)
        ? previous.map((p) =>
            p.id === j.id && !p.containerName ? { ...p, containerName: j.containerName } : p,
          )
        : mergeJobs(previous, [j, ...previous]),
    );
  }
  return { jobs, error, rememberJob };
}
