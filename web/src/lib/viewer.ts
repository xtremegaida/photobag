import { useState } from "react";

/** Where a viewer's image is in its list, and what is on either side. */
export interface Place {
  /** -1 when the image is not (or no longer) in the list. */
  index: number;
  prev?: number;
  next?: number;
}

/**
 * Finds an open image in a list that may change while it is open: images
 * arrive, are removed, or are sorted differently. A viewer remembers the
 * image, never its position, or it would silently show (and delete) another
 * one. For an image that left the list, last is where it was.
 */
export function placeOf(ids: number[], id: number | null, last: number): Place {
  const index = id === null ? -1 : ids.indexOf(id);
  if (index >= 0) return { index, prev: ids[index - 1], next: ids[index + 1] };
  const at = Math.min(Math.max(last, 0), ids.length);
  return { index, prev: ids[at - 1], next: ids[at] };
}

/** placeOf, remembering where the image was last seen. */
export function usePlace(ids: number[], id: number | null): Place {
  const [last, setLast] = useState(0);
  const place = placeOf(ids, id, last);
  if (place.index >= 0 && place.index !== last) setLast(place.index);
  return place;
}
