import { CircleSlash, LoaderCircle, Square } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { ApiError, apiGet, apiSend, toApiError } from '../../api/client';
import type { AIRun } from '../../api/types';
import { Button } from '../../components/ui/Button';
import { FormError } from '../../components/ui/Field';
import { formatDateTime, formatRelative } from '../../lib/format';
import { GenerationError, useTicker } from './GenerateMainContext';
import styles from './GenerateMainContext.module.css';

/** How often a page asks for a running run's state. */
export const runPollMs = 3000;

const timeFormat = new Intl.DateTimeFormat('en', { hour: 'numeric', minute: '2-digit', second: '2-digit' });

const retryReason: Record<string, string> = {
  unavailable: 'The AI provider is unavailable.',
  rate_limited: "The AI provider's per-minute limit was reached.",
};

/**
 * Follows a run on the server (docs/05 section 13). While it runs and the
 * tab is visible, it asks for the product's run every few seconds; when the
 * run ends, or another run has replaced it, onEnded gets it. Returns the run
 * as last seen, and a setter for a run this page just started or canceled.
 */
export function useRun(
  productId: string,
  initial: AIRun | undefined,
  onEnded: (run: AIRun) => void,
): [AIRun | undefined, (run: AIRun) => void] {
  const [run, setRun] = useState(initial);
  const ended = useRef(onEnded);
  ended.current = onEnded;
  // A newer page load (after a refresh) knows better. Keyed by ID and
  // state: a reload returns a new object for the same run.
  const initialId = initial?.id;
  const initialState = initial?.state;
  useEffect(() => setRun(initial), [initialId, initialState]);

  const id = run?.id;
  const running = run?.state === 'running';
  useEffect(() => {
    if (!id || !running) return;
    let stopped = false;
    const check = async () => {
      if (document.visibilityState === 'hidden') return;
      try {
        const { run: now } = await apiGet<{ run: AIRun | null }>(`/api/products/${productId}/ai-run`);
        if (stopped || !now) return;
        setRun(now);
        if (now.id !== id || now.state !== 'running') ended.current(now);
      } catch {
        // Try again at the next check.
      }
    };
    const timer = setInterval(check, runPollMs);
    return () => {
      stopped = true;
      clearInterval(timer);
    };
  }, [productId, id, running]);

  return [run, setRun];
}

function minutesAndSeconds(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${s % 60} s`;
}

/**
 * A run as people see it: while running, what it does, for how long, who
 * started it, any wait before the next try, and Cancel for the person who
 * started it and the leads; once ended without saving, why. A done run
 * isn't shown: its draft is.
 */
export function RunStatus({ run, productId, onCanceled }: { run: AIRun; productId: string; onCanceled: (run: AIRun) => void }) {
  const running = run.state === 'running';
  const [now] = useTicker(running);
  const [canceling, setCanceling] = useState(false);
  const [cancelError, setCancelError] = useState<ApiError>();

  const cancel = async () => {
    setCanceling(true);
    setCancelError(undefined);
    try {
      onCanceled(await apiSend<AIRun>('POST', `/api/products/${productId}/ai-run/cancel`, { id: run.id }));
    } catch (err) {
      setCancelError(toApiError(err));
    } finally {
      setCanceling(false);
    }
  };

  const model = run.model ? ` (${run.model})` : '';
  if (running) {
    const waiting = run.nextTryAt && new Date(run.nextTryAt).getTime() > now;
    const last = run.retries[run.retries.length - 1];
    return (
      <div className={styles.generate}>
        <p className={styles.progress} role="status">
          <LoaderCircle size={14} className={styles.spin} aria-hidden="true" />
          {run.what} with {run.provider}
          {model} · {minutesAndSeconds(now - new Date(run.startedAt).getTime())} · started by {run.by.name}
        </p>
        {waiting && last && (
          <p className={styles.reason}>
            {retryReason[last.kind] ?? 'The try failed.'} Trying again at {timeFormat.format(new Date(run.nextTryAt!))} (try {run.try} of {run.maxTries}).
          </p>
        )}
        {!waiting && run.try > 1 && (
          <p className={styles.reason}>
            Try {run.try} of {run.maxTries}.
          </p>
        )}
        <p className={styles.reason}>The run continues on the server: you can leave this page. Its draft waits for review when it is done.</p>
        {run.canCancel && (
          <div className={styles.row}>
            <Button size="sm" icon={Square} onClick={cancel} busy={canceling}>
              Cancel
            </Button>
          </div>
        )}
        {cancelError && <FormError message={cancelError.message} />}
      </div>
    );
  }

  const when = run.endedAt && (
    <time dateTime={run.endedAt} title={formatDateTime(run.endedAt)}>
      {formatRelative(run.endedAt)}
    </time>
  );
  if (run.state === 'failed' && run.error) {
    const e = run.error;
    return (
      <div className={styles.generate}>
        <GenerationError
          error={new ApiError(0, e.code, e.message, [], { checks: e.checks, retryAfterSeconds: e.retryAfterSeconds })}
          context={
            <>
              {run.what} failed {when}, after {run.try === 1 ? '1 try' : `${run.try} tries`}.
            </>
          }
        />
      </div>
    );
  }
  if (run.state === 'canceled' || run.state === 'interrupted') {
    return (
      <p className={styles.progress} role="status">
        <CircleSlash size={14} aria-hidden="true" />
        <span>
          {run.what} {run.state === 'canceled' ? `was canceled by ${run.endedBy?.name ?? 'someone'}` : 'was interrupted: the server stopped'} {when}.
          Nothing was saved.
        </span>
      </p>
    );
  }
  return null;
}
