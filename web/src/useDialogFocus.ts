import { useEffect } from 'react';

// Moves the keyboard focus into the open dialog, keeps Tab inside it and gives
// the focus back when it closes. The key says which dialog is open, if any.
export function useDialogFocus(modal: string) {
  useEffect(() => {
    if (!modal) return;
    const previous = document.activeElement as HTMLElement | null;
    const dialog = document.querySelector<HTMLElement>('[role="dialog"]');
    if (!dialog) return;
    const focusable = () =>
      Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'button:not([disabled]),input:not([disabled]),textarea:not([disabled]),select:not([disabled]),[tabindex="0"]',
        ),
      );
    const items = focusable();
    if (!dialog.contains(document.activeElement)) items[0]?.focus();
    const trap = (e: KeyboardEvent) => {
      if (e.key !== 'Tab') return;
      // Tab belongs to the shell while the terminal has focus.
      if ((e.target as HTMLElement | null)?.closest('.terminal-host')) return;
      const els = focusable();
      if (!els.length) return;
      if (
        e.shiftKey &&
        (document.activeElement === els[0] || !dialog.contains(document.activeElement))
      ) {
        e.preventDefault();
        els.at(-1)?.focus();
      } else if (
        !e.shiftKey &&
        (document.activeElement === els.at(-1) || !dialog.contains(document.activeElement))
      ) {
        e.preventDefault();
        els[0]?.focus();
      }
    };
    document.addEventListener('keydown', trap);
    return () => {
      document.removeEventListener('keydown', trap);
      previous?.focus();
    };
  }, [modal]);
}
