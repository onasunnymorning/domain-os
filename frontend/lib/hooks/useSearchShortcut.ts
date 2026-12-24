'use client';

import { useEffect, type RefObject } from 'react';

function isTypingTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName);
}

/**
 * Pressing `key` ("/" unless told otherwise) anywhere on the page moves the
 * caret to the search field inside `ref`. Put `ref` on the element around the
 * field.
 *
 * The key is left alone where it is text (a field, an editor), where it
 * belongs to something on top of the page (a dialog, an open menu) and when it
 * is part of a browser or application shortcut.
 */
export function useSearchShortcut(ref: RefObject<HTMLElement | null>, key = '/') {
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== key || e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
      if (isTypingTarget(e.target)) return;
      if (e.target instanceof Element && e.target.closest('[role="dialog"], [role="listbox"], [role="menu"]')) return;
      const input = ref.current?.querySelector('input');
      if (!input) return;
      // Without this the key would also be typed into the field it just focused.
      e.preventDefault();
      input.focus();
      input.select();
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [ref, key]);
}
