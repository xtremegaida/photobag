import type { KeyboardEvent } from "react";

/**
 * Makes the picture in a tile work as a button: Enter opens it, Space (or
 * Enter with Ctrl or Shift) selects it. The mouse is left to the tile. A
 * real button would keep Firefox from dragging the tile it is in.
 */
export function tileButton(open: () => void, select?: (e: { shiftKey: boolean }) => void) {
  return {
    role: "button",
    "data-open": true,
    onKeyDown: (e: KeyboardEvent) => {
      if (e.target !== e.currentTarget || e.altKey || (e.key !== "Enter" && e.key !== " ")) return;
      e.preventDefault();
      if (e.repeat) return;
      if (select && (e.key === " " || e.ctrlKey || e.metaKey || e.shiftKey)) select(e);
      else open();
    },
  };
}
