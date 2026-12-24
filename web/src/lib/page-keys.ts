import { useHotkeys } from "@mantine/hooks";

type PageKey = [key: string, act: (e: KeyboardEvent) => void];

/**
 * Keys that act on the page, such as Esc to clear a selection. Those pressed
 * in a dialog or menu are for that alone: Esc closes it, and must not reach
 * the page once it is gone. Enter on a button or link presses that.
 */
export function usePageKeys(keys: PageKey[]) {
  useHotkeys(
    keys.map(([key, act]) => [
      key,
      (e: KeyboardEvent) => {
        const at = e.target instanceof Element ? e.target : null;
        if (at?.closest("[role=dialog], [role=menu], [role=listbox]")) return;
        if (e.key === "Enter" && at?.closest("button, a, [role=button]")) return;
        e.preventDefault();
        act(e);
      },
      { preventDefault: false },
    ]),
  );
}
