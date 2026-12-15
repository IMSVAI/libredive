import { useEffect, useRef, type RefObject } from "react";

/**
 * Floating menus close on a pointer press outside them and on Escape. Native
 * <details> only toggles from its own summary, so every popover in the app
 * routes through one of these two hooks to keep the behaviour uniform.
 */
export function useDismissOnOutside(
  ref: RefObject<HTMLElement | null>,
  dismiss: () => void,
) {
  const latest = useRef(dismiss);
  latest.current = dismiss;
  useEffect(() => {
    function closeOnOutsidePointer(event: PointerEvent) {
      if (!ref.current?.contains(event.target as Node)) latest.current();
    }
    function closeOnEscape(event: KeyboardEvent) {
      if (event.key === "Escape") latest.current();
    }
    document.addEventListener("pointerdown", closeOnOutsidePointer);
    document.addEventListener("keydown", closeOnEscape);
    return () => {
      document.removeEventListener("pointerdown", closeOnOutsidePointer);
      document.removeEventListener("keydown", closeOnEscape);
    };
  }, [ref]);
}

/**
 * Same behaviour for <details>-based menus. `root` may be the menu itself or a
 * container holding many of them (one per row, say). `selector` narrows which
 * descendants count as menus so inline disclosures are left alone.
 */
export function useDetailsDismiss(
  root: RefObject<HTMLElement | null>,
  selector = "details[open]",
) {
  useEffect(() => {
    function openMenus() {
      const node = root.current;
      if (!node) return [];
      const menus = Array.from(
        node.querySelectorAll<HTMLDetailsElement>(selector),
      );
      if (node instanceof HTMLDetailsElement && node.open) menus.unshift(node);
      return menus;
    }
    function closeOnOutsidePointer(event: PointerEvent) {
      for (const menu of openMenus())
        if (!menu.contains(event.target as Node)) menu.open = false;
    }
    function closeOnEscape(event: KeyboardEvent) {
      if (event.key !== "Escape") return;
      for (const menu of openMenus()) {
        menu.open = false;
        menu.querySelector<HTMLElement>(":scope > summary")?.focus();
      }
    }
    document.addEventListener("pointerdown", closeOnOutsidePointer);
    document.addEventListener("keydown", closeOnEscape);
    return () => {
      document.removeEventListener("pointerdown", closeOnOutsidePointer);
      document.removeEventListener("keydown", closeOnEscape);
    };
  }, [root, selector]);
}
