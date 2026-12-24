import { ActionIcon, Modal, ScrollArea, Tooltip } from "@mantine/core";
import { useHotkeys } from "@mantine/hooks";
import { IconChevronLeft, IconChevronRight, IconPlayerPlay, IconX } from "@tabler/icons-react";
import { useEffect, type Dispatch, type SetStateAction } from "react";
import { preload, previewUrl } from "../api/client";
import { useImage } from "../api/hooks";
import { usePlace } from "../lib/viewer";
import { ImageInfo } from "./ImageInfo";
import classes from "./Lightbox.module.css";

interface LightboxProps {
  ids: number[];
  /** The open image's id. */
  open: number | null;
  setOpen: Dispatch<SetStateAction<number | null>>;
  /** Whether the list is the trash, which restored images leave. */
  trash?: boolean;
  /** Starts a slideshow from an image. */
  onPlay?: (index: number) => void;
}

const SIZE = window.devicePixelRatio > 1.5 || window.innerWidth > 1800 ? 2560 : 1600;

/** Full-screen viewer with metadata panel; ←/→ to browse, Esc to close. */
export function Lightbox({ ids, open: id, setOpen, trash, onPlay }: LightboxProps) {
  const { index, prev, next } = usePlace(ids, id);
  const { data: im } = useImage(id ?? undefined);
  const onClose = () => setOpen(null);
  const go = (to: number | undefined) => to !== undefined && setOpen(to);
  useHotkeys(
    id !== null
      ? [
          ["ArrowLeft", () => go(prev)],
          ["ArrowRight", () => go(next)],
        ]
      : [],
  );
  useEffect(() => {
    if (id === null) return;
    for (const n of [next, prev, index >= 0 ? ids[index + 2] : undefined]) if (n) preload(previewUrl(n, SIZE));
  }, [id, index, prev, next, ids]);
  // After its image was trashed or restored, unless another was opened.
  const gone = () => setOpen((cur) => (cur === id ? (next ?? prev ?? null) : cur));

  return (
    <Modal opened={id !== null} onClose={onClose} fullScreen withCloseButton={false} padding={0} transitionProps={{ duration: 0 }}>
      {id !== null && (
        <div className={classes.root}>
          <div className={classes.stage} onClick={(e) => e.target === e.currentTarget && onClose()}>
            <img key={id} src={previewUrl(id, SIZE)} alt={im?.caption || im?.name || ""} />
            <span className={classes.counter}>
              {index >= 0 ? index + 1 : "–"} / {ids.length}
            </span>
            <div className={classes.top}>
              {onPlay && index >= 0 && (
                <Tooltip label="Slideshow from here">
                  <ActionIcon variant="filled" color="dark" size="lg" onClick={() => onPlay(index)} aria-label="Slideshow from here">
                    <IconPlayerPlay size={18} />
                  </ActionIcon>
                </Tooltip>
              )}
              <ActionIcon variant="filled" color="dark" size="lg" onClick={onClose} aria-label="Close">
                <IconX size={18} />
              </ActionIcon>
            </div>
            {prev !== undefined && (
              <ActionIcon
                className={`${classes.nav} ${classes.prev}`}
                variant="filled"
                color="dark"
                size="xl"
                radius="xl"
                onClick={() => go(prev)}
                aria-label="Previous"
              >
                <IconChevronLeft />
              </ActionIcon>
            )}
            {next !== undefined && (
              <ActionIcon
                className={`${classes.nav} ${classes.next}`}
                variant="filled"
                color="dark"
                size="xl"
                radius="xl"
                onClick={() => go(next)}
                aria-label="Next"
              >
                <IconChevronRight />
              </ActionIcon>
            )}
          </div>
          <ScrollArea className={classes.panel}>
            <ImageInfo id={id} onTrashed={gone} onRestored={trash ? gone : undefined} />
          </ScrollArea>
        </div>
      )}
    </Modal>
  );
}
