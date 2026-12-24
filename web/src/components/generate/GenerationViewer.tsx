import { ActionIcon, Alert, Center, Loader, Modal, ScrollArea } from "@mantine/core";
import { useHotkeys } from "@mantine/hooks";
import { IconChevronLeft, IconChevronRight, IconX } from "@tabler/icons-react";
import { useEffect, type Dispatch, type SetStateAction } from "react";
import { errorMessage, preload } from "../../api/client";
import { generationPreview, useGeneration } from "../../api/generate";
import type { GenerateRequest } from "../../api/types";
import { usePlace } from "../../lib/viewer";
import classes from "../Lightbox.module.css";
import { GenerationInfo } from "./GenerationInfo";

const SIZE = window.devicePixelRatio > 1.5 || window.innerWidth > 1800 ? 2560 : 1600;

/** Full-screen viewer for an experiment's images; ←/→ to browse. */
export function GenerationViewer({
  ids,
  shas,
  open: id,
  setOpen,
  onUse,
  count,
}: {
  ids: number[];
  /** The content of each generation, which versions its image URLs. */
  shas: Map<number, string>;
  /** The open image's id. */
  open: number | null;
  setOpen: Dispatch<SetStateAction<number | null>>;
  onUse: (r: GenerateRequest) => void;
  count: number;
}) {
  const { index, prev, next } = usePlace(ids, id);
  const { data: g, error } = useGeneration(id ?? undefined);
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
    for (const n of [next, prev]) if (n) preload(generationPreview({ id: n, sha256: shas.get(n) }, SIZE));
  }, [id, prev, next, shas]);
  // After its image was moved or deleted, unless another was opened.
  const gone = () => setOpen((cur) => (cur === id ? (next ?? prev ?? null) : cur));
  return (
    <Modal opened={id !== null} onClose={onClose} fullScreen withCloseButton={false} padding={0} transitionProps={{ duration: 0 }}>
      {id !== null && (
        <div className={classes.root}>
          <div className={classes.stage} onClick={(e) => e.target === e.currentTarget && onClose()}>
            <img key={id} src={generationPreview({ id, sha256: shas.get(id) ?? (g?.id === id ? g.sha256 : undefined) }, SIZE)} alt="" />
            <span className={classes.counter}>
              {index >= 0 ? index + 1 : "–"} / {ids.length}
            </span>
            <div className={classes.top}>
              <ActionIcon variant="filled" color="dark" size="lg" onClick={onClose} aria-label="Close">
                <IconX size={18} />
              </ActionIcon>
            </div>
            {prev !== undefined && (
              <ActionIcon className={`${classes.nav} ${classes.prev}`} variant="filled" color="dark" size="xl" radius="xl" onClick={() => go(prev)} aria-label="Previous">
                <IconChevronLeft />
              </ActionIcon>
            )}
            {next !== undefined && (
              <ActionIcon className={`${classes.nav} ${classes.next}`} variant="filled" color="dark" size="xl" radius="xl" onClick={() => go(next)} aria-label="Next">
                <IconChevronRight />
              </ActionIcon>
            )}
          </div>
          <ScrollArea className={classes.panel}>
            <div style={{ padding: "var(--mantine-spacing-md)" }}>
              {g && g.id === id ? (
                <GenerationInfo
                  key={g.id}
                  g={g}
                  count={count}
                  onUse={(r) => {
                    onUse(r);
                    onClose();
                  }}
                  onGone={gone}
                />
              ) : error ? (
                <Alert color="red" title="Could not load this image">
                  {errorMessage(error)}
                </Alert>
              ) : (
                <Center p="xl">
                  <Loader size="sm" />
                </Center>
              )}
            </div>
          </ScrollArea>
        </div>
      )}
    </Modal>
  );
}
