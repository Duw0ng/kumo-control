import type { Advice } from './projects';
import { copy, type Language } from './i18n';

export function AdviceList({ advice, lang }: { advice: Advice[]; lang: Language }) {
  const t = copy[lang];
  const levels = { high: t.levelHigh, normal: t.levelNormal, low: t.levelLow };
  const texts: Record<Advice['id'], string> = {
    privileged: t.advPrivileged,
    dockerSocket: t.advSocket,
    anonymousVolume: t.advAnonymous,
    noStopTimeout: t.advStop,
    noStopDatabase: t.advStopDatabase,
    noStopGame: t.advStopGame,
    noStopProxy: t.advStopProxy,
    noRestart: t.advRestart,
    noMounts: t.advMounts,
  };
  return (
    <ul className="advice" aria-label={t.advice}>
      {advice.map((a) => (
        <li key={a.id} className={a.level}>
          <b>{levels[a.level]}</b> {texts[a.id]}
        </li>
      ))}
    </ul>
  );
}
