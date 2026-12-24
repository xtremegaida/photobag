// Tells queries that their data changed: after a change made here, and when
// the server reports one.
import type { Query, QueryClient } from "@tanstack/react-query";

/** Maps server "changed" topics to the query keys they invalidate. */
const topicKeys: Record<string, string[]> = {
  images: ["ids", "count", "image", "detail", "stats", "rankings", "decks", "deck"],
  tags: ["tags", "image", "detail", "ids", "count"],
  trash: ["ids", "count", "stats", "image", "detail", "decks", "deck"],
  decks: ["decks", "deck", "detail"],
  files: ["files", "file-summary", "file-folders"],
  reencode: ["reencode", "reencode-batch", "detail"],
  metrics: ["metrics", "rankings", "detail", "ids"],
  runs: ["runs", "run", "metrics"],
  dedup: ["scans", "scan"],
  analysis: ["detail", "image", "ids", "count", "stats", "analysis-stats", "analysis-plan"],
  "analysis-settings": ["analysis-settings", "analysis-plan"],
  tagger: ["tagger-status"],
  generations: ["generations", "generation", "gen-runs", "experiments", "experiment", "stats", "detail"],
  experiments: ["experiments", "experiment"],
  workflows: ["workflows", "workflow", "workflow-version", "generation"],
  "comfy-settings": ["comfy-settings", "comfy-nodes"],
  thumbnails: ["thumb-settings", "stats"],
};

/**
 * How long changes are collected before anything is fetched again. A change
 * made here is reported twice, by its response and by the server's event,
 * which come within milliseconds of each other.
 */
export const collectMs = 40;
const retryMs = 100;

interface Pending {
  all: boolean;
  /** Query keys, and whether a request under way is to be dropped. */
  keys: Map<string, boolean>;
  /** Queries to fetch again once their current request is done. */
  waiting: Set<Query>;
  timer?: ReturnType<typeof setTimeout>;
}

const pending = new WeakMap<QueryClient, Pending>();

/**
 * Fetches again what a change in these topics affects. After a change made
 * here, requests under way are dropped, as they may miss it. During a job
 * the server reports changes about every second (fromServer): dropping
 * requests then could keep a slow one from ever finishing, so those are
 * waited for and then sent again.
 */
export function invalidateTopics(qc: QueryClient, topics: string[], fromServer = false) {
  let p = pending.get(qc);
  if (!p) pending.set(qc, (p = { all: false, keys: new Map(), waiting: new Set() }));
  if (topics.includes("all")) p.all = true;
  for (const k of topics.flatMap((t) => topicKeys[t] ?? [])) p.keys.set(k, !fromServer || !!p.keys.get(k));
  if (p.timer === undefined && (p.all || p.keys.size > 0)) schedule(qc, p, collectMs);
}

function schedule(qc: QueryClient, p: Pending, ms: number) {
  p.timer = setTimeout(() => flush(qc, p), ms);
}

function flush(qc: QueryClient, p: Pending) {
  const cache = qc.getQueryCache();
  const now = new Set<Query>();
  const later = new Set<Query>();
  const add = (q: Query, drop: boolean) => {
    // A query's first request cannot be dropped, only followed by another.
    const wait = q.state.fetchStatus === "fetching" && (!drop || q.state.data === undefined);
    (wait ? later : now).add(q);
  };
  if (p.all) cache.getAll().forEach((q) => add(q, true));
  p.waiting.forEach((q) => add(q, false));
  for (const [key, drop] of p.keys) cache.findAll({ queryKey: [key] }).forEach((q) => add(q, drop));
  now.forEach((q) => later.delete(q));
  p.all = false;
  p.keys.clear();
  p.waiting = later;
  p.timer = undefined;
  if (now.size > 0) qc.invalidateQueries({ predicate: (q) => now.has(q) });
  if (later.size > 0) schedule(qc, p, retryMs);
}
