import type { CloudRule, FirewallRule } from './types';

type Opening = { port: string; proto: string; from: string };

const range = (port: string): [number, number] => {
  const [a, b] = port.split(':').map(Number);
  return port ? [a, b || a] : [0, 65535];
};
const sameFrom = (a: string, b: string) =>
  a.replace(/\/(32|128)$/, '') === b.replace(/\/(32|128)$/, '');

// Tells whether the provider lets in all that a rule of the server lets in.
export function cloudLets(rules: CloudRule[], r: Opening): boolean {
  const [low, high] = range(r.port);
  return rules.some((c) => {
    const [a, b] = range(c.port);
    return (
      (c.proto === r.proto || c.proto === '') &&
      a <= low &&
      high <= b &&
      (c.from === '' || sameFrom(c.from, r.from))
    );
  });
}

// The rule that Kumo made in the provider for the same opening.
export const twin = (rules: CloudRule[], r: Opening): CloudRule | undefined =>
  rules.find(
    (c) =>
      c.id && c.port === r.port && c.proto === (r.proto || c.proto) && sameFrom(c.from, r.from),
  );

// Openings of the provider that no rule of the server repeats. They still
// matter for the ports that Docker publishes.
export const onlyCloud = (rules: CloudRule[], local: FirewallRule[]): CloudRule[] =>
  rules.filter(
    (c) =>
      c.proto !== 'other' &&
      !local.some(
        (r) =>
          r.action === 'allow' &&
          r.port === c.port &&
          (r.proto === c.proto || !r.proto) &&
          sameFrom(r.from, c.from),
      ),
  );
