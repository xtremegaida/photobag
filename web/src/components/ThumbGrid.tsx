import { Checkbox } from "@mantine/core";
import { memo, useState, type MouseEvent, type ReactNode } from "react";
import { thumbUrl } from "../api/client";
import { useImage } from "../api/hooks";
import { tileButton } from "../lib/tile-button";
import classes from "./ThumbGrid.module.css";
import { TileGrid } from "./TileGrid";

export interface ThumbGridProps {
  ids: number[];
  /** Target tile edge in px (the grid fits as many columns as possible). */
  size: number;
  selected?: Set<number>;
  focused?: number;
  /** Plain click. */
  onOpen: (index: number) => void;
  /** Ctrl/Cmd-click or checkbox (range=true for shift-click). */
  onSelect?: (id: number, range: boolean) => void;
  fit?: boolean;
  captions?: boolean;
  badge?: (id: number) => ReactNode;
  scrollToIndex?: number;
}

const GAP = 6;

/**
 * A virtualised grid of square thumbnails. From the keyboard, the arrow
 * keys move between them, Enter opens one and Space selects it.
 */
export function ThumbGrid({
  ids,
  size,
  selected,
  focused,
  onOpen,
  onSelect,
  fit,
  captions,
  badge,
  scrollToIndex,
}: ThumbGridProps) {
  const [scroller, setScroller] = useState<HTMLDivElement | null>(null);
  const selecting = !!selected && selected.size > 0;
  return (
    <div
      ref={setScroller}
      className={classes.scroller}
      data-selecting={selecting || undefined}
      data-captions={captions || undefined}
    >
      <TileGrid scroller={scroller} count={ids.length} min={size} gap={GAP} height={(w) => w} show={scrollToIndex}>
        {(index, { width, tabIndex }) => (
          <Thumb
            key={ids[index]}
            id={ids[index]}
            index={index}
            size={width}
            tabIndex={tabIndex}
            selected={selected?.has(ids[index]) ?? false}
            focused={focused === index}
            fit={fit}
            onOpen={onOpen}
            onSelect={onSelect}
            badge={badge?.(ids[index])}
          />
        )}
      </TileGrid>
    </div>
  );
}

interface ThumbProps {
  id: number;
  index: number;
  size: number;
  tabIndex: 0 | -1;
  selected: boolean;
  focused: boolean;
  fit?: boolean;
  onOpen: (index: number) => void;
  onSelect?: (id: number, range: boolean) => void;
  badge?: ReactNode;
}

const Thumb = memo(function Thumb({ id, index, size, tabIndex, selected, focused, fit, onOpen, onSelect, badge }: ThumbProps) {
  const { data: im } = useImage(id);
  const click = (e: MouseEvent) => {
    if (onSelect && (e.ctrlKey || e.metaKey || e.shiftKey)) {
      e.preventDefault();
      onSelect(id, e.shiftKey);
    } else {
      onOpen(index);
    }
  };
  return (
    <div
      className={classes.tile}
      style={{ width: size, height: size }}
      data-tile={index}
      data-selected={selected || undefined}
      data-focused={focused || undefined}
      data-fit={fit || undefined}
      onClick={click}
      title={im ? `${im.name}${im.tags.length ? ` — ${im.tags.join(", ")}` : ""}` : undefined}
    >
      <div
        className={classes.open}
        {...tileButton(() => onOpen(index), onSelect && ((e) => onSelect(id, e.shiftKey)))}
        tabIndex={tabIndex}
        aria-label={im?.name ?? `Image ${index + 1}`}
      >
        <img src={thumbUrl(id)} loading="lazy" decoding="async" draggable={false} alt={im?.caption || im?.name || ""} />
      </div>
      {onSelect && (
        <Checkbox
          className={classes.check}
          checked={selected}
          tabIndex={tabIndex}
          size="sm"
          radius="xl"
          onClick={(e) => {
            e.stopPropagation();
            onSelect(id, e.shiftKey);
          }}
          onChange={() => undefined}
          aria-label="Select"
        />
      )}
      {badge && <div className={classes.badge}>{badge}</div>}
      <div className={classes.caption}>{im?.name}</div>
    </div>
  );
});
