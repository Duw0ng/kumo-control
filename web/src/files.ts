export function joinPath(folder: string, name: string): string {
  return (folder === '/' ? '' : folder) + '/' + name;
}
export function parentPath(path: string): string {
  return path.slice(0, path.lastIndexOf('/')) || '/';
}
// Every folder of a path with its own address, for the breadcrumb.
export function crumbs(path: string): { name: string; path: string }[] {
  const parts = path.split('/').filter(Boolean);
  return [
    { name: '/', path: '/' },
    ...parts.map((name, i) => ({ name, path: '/' + parts.slice(0, i + 1).join('/') })),
  ];
}
export function validName(name: string): boolean {
  return name !== '' && name !== '.' && name !== '..' && !/[/\0]/.test(name) && name.length <= 255;
}
export function formatSize(n: number): string {
  if (n < 1024) return n + ' B';
  const units = ['KiB', 'MiB', 'GiB', 'TiB'];
  let i = -1;
  do {
    n /= 1024;
    i++;
  } while (n >= 1024 && i < units.length - 1);
  return n.toFixed(n < 10 ? 1 : 0) + ' ' + units[i];
}
// A text box only knows "\n". Remember how the file ends its lines so that
// saving does not rewrite all of them. Mixed endings cannot be restored.
export type LineEnding = 'lf' | 'crlf' | 'mixed';
export function lineEnding(text: string): LineEnding {
  const all = text.split('\n').length - 1;
  const windows = text.split('\r\n').length - 1;
  const lone = text.split('\r').length - 1 - windows;
  if (lone > 0 || (windows > 0 && windows !== all)) return 'mixed';
  return windows > 0 ? 'crlf' : 'lf';
}
export const toEditor = (text: string) => text.replace(/\r\n/g, '\n');
export const fromEditor = (text: string, ending: LineEnding) =>
  ending === 'crlf' ? text.replace(/\n/g, '\r\n') : text;
