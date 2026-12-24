import { useElementSize, useMergedRef } from "@mantine/hooks";
import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { useRows } from "./useRows";

export interface TileSlot {
  /** The tile's width in px. */
  width: number;
  /** For whatever in the tile takes the focus: one tile is a tab stop, the arrow keys go to the others. */
  tabIndex: 0 | -1;
}

/**
 * A grid of tiles in rows, of which only those in view are drawn. The tiles
 * carry `data-tile={index}`, and inside it is an element with `tileButton`.
 */
export function TileGrid({
  scroller,
  count,
  min,
  gap,
  height,
  measured,
  keep,
  show,
  children,
}: {
  scroller: HTMLElement | null;
  count: number;
  /** The least width of a tile in px: as many fit in a row as can. */
  min: number;
  gap: number;
  /** The height of a tile of some width. */
  height: (width: number) => number;
  /** Whether heights differ, so that `height` is only a guess. */
  measured?: boolean;
  /** A tile that stays in the page when it is out of view. */
  keep?: number;
  /** Scrolls to this tile when it changes. */
  show?: number;
  children: (index: number, slot: TileSlot) => ReactNode;
}) {
  const { ref: sizeRef, width } = useElementSize<HTMLDivElement>();
  const body = useRef<HTMLDivElement>(null);
  const ref = useMergedRef(sizeRef, body);
  const cols = Math.max(1, Math.floor((width + gap) / (min + gap)));
  const tile = Math.max(40, Math.floor((width - gap * (cols - 1)) / cols));
  const rowOf = (i: number | undefined) => (i === undefined || i < 0 ? -1 : Math.floor(i / cols));

  const [active, setActive] = useState(-1); // the tile focused last
  const { virtualizer, rows, total, margin } = useRows({
    scroller,
    body,
    count: Math.ceil(count / cols),
    height: height(tile),
    gap,
    keep: [rowOf(keep), rowOf(active)],
  });
  // Without one in view, the first tile drawn is the tab stop.
  const drawn = rows.some((r) => r.index === rowOf(active)) && active < count;
  const stop = drawn ? active : (rows[0]?.index ?? 0) * cols;

  useEffect(() => {
    if (show !== undefined && show >= 0) virtualizer.scrollToIndex(Math.floor(show / cols), { align: "auto" });
  }, [show, cols, virtualizer]);

  const wanted = useRef(-1); // the tile to focus once it is drawn
  useLayoutEffect(() => {
    if (wanted.current < 0) return;
    const el = body.current?.querySelector<HTMLElement>(`[data-tile="${wanted.current}"] [data-open]`);
    wanted.current = -1;
    el?.focus({ preventScroll: true });
  }, [active]);
  const move = (e: KeyboardEvent) => {
    const at = tileOf(e.target);
    if (at < 0 || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    const page = cols * Math.max(1, Math.floor((scroller?.clientHeight ?? 0) / (height(tile) + gap)));
    const to: Record<string, number> = {
      ArrowLeft: at - 1,
      ArrowRight: at + 1,
      ArrowUp: at - cols,
      ArrowDown: at + cols,
      PageUp: Math.max(0, at - page),
      PageDown: Math.min(count - 1, at + page),
      Home: 0,
      End: count - 1,
    };
    const next = to[e.key];
    if (next === undefined) return;
    e.preventDefault();
    if (next < 0 || next >= count || next === at) return;
    virtualizer.scrollToIndex(Math.floor(next / cols), { align: "auto" });
    wanted.current = next;
    setActive(next);
  };

  return (
    <div
      ref={ref}
      style={{ height: total, position: "relative" }}
      onKeyDown={move}
      onFocus={(e) => {
        const at = tileOf(e.target);
        if (at >= 0) setActive(at);
      }}
    >
      {width > 0 &&
        rows.map((row) => {
          const start = row.index * cols;
          return (
            <div
              key={row.key}
              ref={measured ? virtualizer.measureElement : undefined}
              data-index={row.index}
              style={{
                position: "absolute",
                top: row.start - margin,
                left: 0,
                display: "grid",
                gridTemplateColumns: `repeat(${cols}, ${tile}px)`,
                gap,
                height: measured ? undefined : row.size,
              }}
            >
              {Array.from({ length: Math.min(cols, count - start) }, (_, k) =>
                children(start + k, { width: tile, tabIndex: start + k === stop ? 0 : -1 }),
              )}
            </div>
          );
        })}
    </div>
  );
}

function tileOf(el: EventTarget): number {
  const tile = (el as HTMLElement).closest<HTMLElement>("[data-tile]");
  return tile ? Number(tile.dataset.tile) : -1;
}
