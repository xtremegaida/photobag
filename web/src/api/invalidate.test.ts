import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { collectMs, invalidateTopics } from "./invalidate";

/** Watches a query that takes `ms`, counting its requests and answers. */
function watch(qc: QueryClient, key: unknown[], ms: number) {
  const seen = { started: 0, cancelled: 0, data: undefined as number | undefined };
  const observer = new QueryObserver(qc, {
    queryKey: key,
    queryFn: ({ signal }) => {
      const n = ++seen.started;
      return new Promise<number>((resolve, reject) => {
        const t = setTimeout(() => resolve(n), ms);
        signal.addEventListener("abort", () => {
          clearTimeout(t);
          seen.cancelled++;
          reject(new Error("aborted"));
        });
      });
    },
  });
  observer.subscribe((r) => (seen.data = r.data));
  return seen;
}

describe("invalidateTopics", () => {
  let qc: QueryClient;
  beforeEach(() => {
    vi.useFakeTimers();
    qc = new QueryClient();
  });
  afterEach(() => {
    qc.clear();
    vi.useRealTimers();
  });

  it("fetches once for a change reported by its response and by the server", async () => {
    const tags = watch(qc, ["tags"], 10);
    const stats = watch(qc, ["stats"], 10);
    const decks = watch(qc, ["decks"], 10);
    await vi.advanceTimersByTimeAsync(100);
    invalidateTopics(qc, ["images", "tags"], true);
    await vi.advanceTimersByTimeAsync(5);
    invalidateTopics(qc, ["tags"]);
    invalidateTopics(qc, ["trash"], true);
    await vi.advanceTimersByTimeAsync(1000);
    expect([tags.started, stats.started, decks.started]).toEqual([2, 2, 2]);
    expect(tags.data).toBe(2);
  });

  it("drops a request under way after a change made here", async () => {
    const tags = watch(qc, ["tags"], 500);
    await vi.advanceTimersByTimeAsync(600);
    invalidateTopics(qc, ["tags"]);
    await vi.advanceTimersByTimeAsync(300);
    expect(tags.started).toBe(2);
    invalidateTopics(qc, ["tags"]);
    await vi.advanceTimersByTimeAsync(collectMs + 499);
    expect(tags).toMatchObject({ started: 3, cancelled: 1, data: 1 });
    await vi.advanceTimersByTimeAsync(1000);
    expect(tags).toMatchObject({ started: 3, data: 3 });
  });

  it("follows a first request that may have missed the change", async () => {
    const tags = watch(qc, ["tags"], 500);
    await vi.advanceTimersByTimeAsync(100);
    invalidateTopics(qc, ["tags"]);
    await vi.advanceTimersByTimeAsync(2000);
    expect(tags).toMatchObject({ started: 2, cancelled: 0, data: 2 });
  });

  it("lets slow requests finish while the server reports change after change", async () => {
    const ids = watch(qc, ["ids", { text: "a" }], 1500);
    for (let i = 0; i < 10; i++) {
      await vi.advanceTimersByTimeAsync(1000);
      invalidateTopics(qc, ["images"], true);
    }
    expect(ids.cancelled).toBe(0);
    expect(ids.data).toBeGreaterThanOrEqual(4);
    await vi.advanceTimersByTimeAsync(5000);
    const last = ids.started;
    expect(ids.data).toBe(last); // started after the last change
    await vi.advanceTimersByTimeAsync(5000);
    expect(ids.started).toBe(last);
  });

  it("fetches everything again after a lost connection", async () => {
    const seen = [watch(qc, ["tags"], 10), watch(qc, ["anything", 1], 10)];
    await vi.advanceTimersByTimeAsync(100);
    invalidateTopics(qc, ["all"]);
    await vi.advanceTimersByTimeAsync(100);
    expect(seen.map((s) => s.started)).toEqual([2, 2]);
  });
});
