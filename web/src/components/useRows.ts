import { defaultRangeExtractor, useVirtualizer } from "@tanstack/react-virtual";
import { useLayoutEffect, useState, type RefObject } from "react";

/**
 * Draws only the rows in view of a list that scrolls inside `scroller`,
 * possibly below other content. Rows are measured when they are given
 * `measureElement` as their ref (with `data-index`).
 *
 * `scroller` is an element rather than a ref, so that the list is drawn
 * once it is there: keep it in state, with its setter as the ref.
 */
export function useRows({
  scroller,
  body,
  count,
  height,
  gap = 0,
  keep = [],
}: {
  scroller: HTMLElement | null;
  /** The element that holds the rows. */
  body: RefObject<HTMLElement | null>;
  count: number;
  /** The height of a row, or a guess for rows that are measured. */
  height: number;
  gap?: number;
  /** Rows that stay in the page when they are out of view. */
  keep?: number[];
}) {
  const [margin, setMargin] = useState(0);
  const virtualizer = useVirtualizer({
    count,
    getScrollElement: () => scroller,
    estimateSize: () => height,
    gap,
    overscan: 4,
    scrollMargin: margin,
    rangeExtractor: (range) => {
      const rows = defaultRangeExtractor(range);
      const extra = keep.filter((r) => r >= 0 && r < count && !rows.includes(r));
      return extra.length ? [...rows, ...extra].sort((a, b) => a - b) : rows;
    },
  });
  // Checked after every render, as what is above the rows may have changed.
  // (The margin does not move the rows' container, so this settles.)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useLayoutEffect(() => {
    if (!scroller || !body.current) return;
    const top = body.current.getBoundingClientRect().top - scroller.getBoundingClientRect().top - scroller.clientTop + scroller.scrollTop;
    if (Math.abs(top - margin) >= 1) setMargin(Math.round(top));
  });
  useLayoutEffect(() => virtualizer.measure(), [height, gap, virtualizer]);

  const rows = virtualizer.getVirtualItems();
  const total = virtualizer.getTotalSize();
  return {
    virtualizer,
    margin,
    rows,
    total,
    /** The space the rows left out take above and below, for tables. */
    before: rows.length ? rows[0].start - margin : 0,
    after: rows.length ? Math.max(0, total - (rows[rows.length - 1].end - margin)) : 0,
  };
}
