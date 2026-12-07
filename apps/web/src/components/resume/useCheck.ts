"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { type Check, type Choices, fullChoices, type Preview } from "@/lib/resume";

/**
 * One check, with the person's ticks. Ticks show at once and are saved a moment later; the server answers with the
 * resume and the estimate as they now are. While the writer is working the check is read again every little while,
 * without overwriting ticks that are still on their way.
 */
export function useCheck(id: string) {
  const [check, setCheck] = useState<Check | null>(null);
  const [choices, setChoices] = useState<Choices>(() => fullChoices(null));
  const [preview, setPreview] = useState<Preview | null>(null);
  const [error, setError] = useState("");
  const [saveError, setSaveError] = useState("");
  const [saving, setSaving] = useState(false);
  const [tick, setTick] = useState(0);

  const latest = useRef(choices);
  const edits = useRef(0); // how many times the choices changed
  const stored = useRef(0); // the last change the server has
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const queue = useRef<Promise<unknown>>(Promise.resolve());

  useEffect(() => {
    let live = true;
    let again: ReturnType<typeof setTimeout> | null = null;
    const load = async () => {
      const before = edits.current;
      try {
        const c = await api<Check>(`/resume/checks/${id}`);
        if (!live) return;
        setCheck(c);
        setError("");
        // take the server's choices and preview only when nothing local is newer
        if (before === edits.current && edits.current === stored.current) {
          latest.current = fullChoices(c.choices);
          setChoices(latest.current);
          setPreview(c.preview);
        }
        if (c.status === "writing") again = setTimeout(load, 1500);
      } catch (e) {
        if (!live) return;
        setError(e instanceof ApiError ? e.message : "Could not reach the server");
      }
    };
    load();
    return () => {
      live = false;
      if (again) clearTimeout(again);
    };
  }, [id, tick]);

  /** Sends the newest choices now. Saves run one after another so an older one never lands last. */
  const flush = useCallback((): Promise<boolean> => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    const run = queue.current.then(async () => {
      const n = edits.current;
      if (n === stored.current) return true;
      try {
        const p = await api<Preview>(`/resume/checks/${id}/choices`, { method: "PUT", body: JSON.stringify(latest.current) });
        stored.current = n;
        if (n === edits.current) {
          setPreview(p);
          setSaving(false);
        }
        setSaveError("");
        return true;
      } catch (e) {
        setSaveError(e instanceof ApiError ? e.message : "Your last change was not saved.");
        setSaving(false);
        return false;
      }
    });
    queue.current = run;
    return run;
  }, [id]);

  const change = useCallback((next: (c: Choices) => Choices) => {
    latest.current = next(latest.current);
    edits.current += 1;
    setChoices(latest.current);
    setSaving(true);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(flush, 400);
  }, [flush]);

  // leaving the page sends what is still waiting
  useEffect(() => () => { flush(); }, [flush]);

  const reload = useCallback(() => setTick((t) => t + 1), []);
  return { check, choices, preview, error, saveError, saving, change, flush, reload };
}
