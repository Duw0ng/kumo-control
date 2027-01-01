import { useState } from 'react';
import type { Task, TaskChange } from './types';
import { AskDialog } from './AskDialog';
import { describe, firstWhen, fromCron, toCron, type Every } from './schedule';
import { copy, type Language } from './i18n';

export function TaskDialog({
  task,
  zone,
  lang,
  onSave,
  onClose,
}: {
  task: Task | null;
  zone: string;
  lang: Language;
  onSave: (c: TaskChange) => Promise<string>;
  onClose: () => void;
}) {
  const t = copy[lang];
  const [name, setName] = useState(task?.name || '');
  const [command, setCommand] = useState(task?.command || '');
  const [when, setWhen] = useState(task ? fromCron(task.schedule) : firstWhen);
  const set = (change: Partial<typeof when>) => setWhen({ ...when, ...change });
  const ideas = [
    { name: t.tkIdeaPrune, command: 'docker image prune -af --filter "until=168h"' },
    { name: t.tkIdeaRestart, command: 'docker restart ' + t.tkIdeaContainer },
    {
      name: t.tkIdeaDisk,
      command:
        'use=$(df --output=pcent / | tail -1 | tr -dc 0-9)\necho "$use %"\n[ "$use" -lt 85 ]',
    },
    { name: t.tkIdeaWeb, command: 'curl -fsS -m 20 -o /dev/null https://' + t.tkIdeaSite },
  ];
  const schedule = toCron(when);
  const days = Array.from({ length: 7 }, (_, i) =>
    new Intl.DateTimeFormat(lang, { weekday: 'long', timeZone: 'UTC' }).format(
      new Date(Date.UTC(2023, 0, 1 + i)),
    ),
  );
  return (
    <AskDialog
      title={task ? t.tkEdit + ' · ' + task.name : t.tkNew}
      action={t.tkSave}
      lang={lang}
      onClose={onClose}
      run={() => onSave({ id: task?.id || '', action: 'save', name, schedule, command })}
    >
      {!task && (
        <div className="action-row ideas">
          <span className="muted tiny">{t.tkIdeas}</span>
          {ideas.map((i) => (
            <button
              type="button"
              className="secondary small"
              key={i.name}
              onClick={() => {
                setName(i.name);
                setCommand(i.command);
              }}
            >
              {i.name}
            </button>
          ))}
        </div>
      )}
      <label>
        {t.name}
        <input
          required
          maxLength={60}
          autoComplete="off"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <label>
        {t.tkCommand}
        <textarea
          required
          className="mono"
          rows={5}
          maxLength={20000}
          spellCheck={false}
          value={command}
          onChange={(e) => setCommand(e.target.value)}
        />
      </label>
      <p className="muted tiny">{t.tkCommandHelp}</p>
      <div className="when">
        <label>
          {t.tkWhen}
          <select
            value={when.every}
            onChange={(e) => {
              const every = e.target.value as Every;
              set({
                every,
                custom: schedule,
                step: every === 'minutes' ? 15 : 1,
                time: every === 'hours' ? '00:00' : when.every === 'hours' ? '03:00' : when.time,
              });
            }}
          >
            <option value="minutes">{t.tkMinutes}</option>
            <option value="hours">{t.tkHours}</option>
            <option value="day">{t.tkDay}</option>
            <option value="week">{t.tkWeek}</option>
            <option value="month">{t.tkMonth}</option>
            <option value="custom">{t.tkCustom}</option>
          </select>
        </label>
        {(when.every === 'minutes' || when.every === 'hours') && (
          <label>
            {t.tkEach}
            <select value={when.step} onChange={(e) => set({ step: Number(e.target.value) })}>
              {(when.every === 'minutes' ? [5, 10, 15, 20, 30] : [1, 2, 3, 4, 6, 8, 12]).map(
                (n) => (
                  <option key={n}>{n}</option>
                ),
              )}
            </select>
          </label>
        )}
        {when.every === 'week' && (
          <label>
            {t.tkWeekday}
            <select value={when.weekday} onChange={(e) => set({ weekday: Number(e.target.value) })}>
              {[1, 2, 3, 4, 5, 6, 0].map((n) => (
                <option key={n} value={n}>
                  {days[n]}
                </option>
              ))}
            </select>
          </label>
        )}
        {when.every === 'month' && (
          <label>
            {t.tkMonthDay}
            <input
              type="number"
              required
              min={1}
              max={28}
              value={when.day}
              onChange={(e) => set({ day: Number(e.target.value) })}
            />
          </label>
        )}
        {(when.every === 'day' || when.every === 'week' || when.every === 'month') && (
          <label>
            {t.tkTime}
            <input
              type="time"
              required
              value={when.time}
              onChange={(e) => e.target.value && set({ time: e.target.value.slice(0, 5) })}
            />
          </label>
        )}
        {when.every === 'custom' && (
          <label>
            {t.tkCron}
            <input
              required
              className="mono"
              spellCheck={false}
              value={when.custom}
              onChange={(e) => set({ custom: e.target.value })}
            />
          </label>
        )}
      </div>
      <p className="muted tiny">
        {describe(schedule, lang)} <code>{schedule}</code> · {t.tkZone} {zone}
      </p>
    </AskDialog>
  );
}
