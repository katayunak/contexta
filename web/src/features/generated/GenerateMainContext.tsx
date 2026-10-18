import { LoaderCircle, OctagonAlert, Sparkles } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router';
import { apiSend, toApiError, type ApiError } from '../../api/client';
import type { DraftView, GenerateStatus } from '../../api/types';
import { useShell } from '../../components/layout/shellContext';
import { Button } from '../../components/ui/Button';
import { plural } from '../../lib/labels';
import { aiErrorTitle } from './documentText';
import styles from './GenerateMainContext.module.css';

const geminiTerms = 'https://ai.google.dev/gemini-api/terms';

/**
 * The current time, updated every second while `active`. Callers set it when
 * they start timing, so a countdown never begins from an older time.
 */
function useTicker(active: boolean): [number, (now: number) => void] {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [active]);
  return [now, setNow];
}

/**
 * Generate main context, for the Product Manager and the supervisor. It
 * shows what will be sent where before anything is sent, the progress of
 * the (synchronous) generation, and why a generation failed. A new draft
 * opens for review; nothing is approved automatically.
 */
export function GenerateMainContext({ status }: { status: GenerateStatus }) {
  const { product } = useShell();
  const navigate = useNavigate();
  const [confirming, setConfirming] = useState(false);
  const [startedAt, setStartedAt] = useState<number>();
  const [error, setError] = useState<ApiError>();
  const [retryAt, setRetryAt] = useState<number>();
  const [now, setNow] = useTicker(startedAt !== undefined || retryAt !== undefined);
  // Leaving the page doesn't cancel a generation; its draft then waits on the Overview.
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const waitSeconds = retryAt ? Math.max(0, Math.ceil((retryAt - now) / 1000)) : 0;
  const running = startedAt !== undefined;
  useEffect(() => {
    if (retryAt && waitSeconds === 0) setRetryAt(undefined);
  }, [retryAt, waitSeconds]);

  const generate = async () => {
    setConfirming(false);
    setError(undefined);
    const start = Date.now();
    setNow(start);
    setStartedAt(start);
    try {
      const draft = await apiSend<DraftView>('POST', `/api/products/${product.id}/main-context/drafts`);
      if (mounted.current) navigate(`/p/${product.id}/generated/${encodeURIComponent(draft.id)}`);
    } catch (err) {
      const e = toApiError(err);
      setError(e);
      if (e.code === 'ai_rate_limited' && e.retryAfterSeconds) {
        const failedAt = Date.now();
        setNow(failedAt);
        setRetryAt(failedAt + e.retryAfterSeconds * 1000);
      }
    } finally {
      setStartedAt(undefined);
    }
  };

  const model = status.model ? ` (${status.model})` : '';
  return (
    <div className={styles.generate}>
      <div className={styles.row}>
        <Button
          variant="primary"
          size="sm"
          icon={Sparkles}
          onClick={() => setConfirming(true)}
          disabled={!status.allowed || waitSeconds > 0 || confirming}
          busy={running}
        >
          Generate main context
        </Button>
        {!status.allowed && status.reason && <p className={styles.reason}>{status.reason}</p>}
        {waitSeconds > 0 && (
          <p className={styles.reason} role="status">
            The provider asked Contexta to wait. Try again in {waitSeconds} s.
          </p>
        )}
      </div>

      {confirming && (
        <section className={styles.notice} aria-labelledby="generate-notice-title">
          <h4 id="generate-notice-title" className={styles.noticeTitle}>
            Before you generate
          </h4>
          <p>
            Contexta sends {plural(status.items ?? 0, 'approved, merged item', 'approved, merged items')} of {product.name}, its brief
            and the rules engine's findings to <strong>{status.provider}</strong>
            {model}. Drafts, pending reviews, contributions awaiting merge, rejected and feature-branch work, activity, people's names and
            emails, and keys are never sent.
          </p>
          {status.provider === 'gemini' ? (
            <p>
              <strong>On Gemini's unpaid tier</strong>, Google may use prompts and responses to improve its products, and human reviewers
              may read them. In the EEA, Switzerland and the UK, the paid terms apply to all use. Don't send confidential product context on
              the free tier until you have checked the{' '}
              <a href={geminiTerms} target="_blank" rel="noreferrer noopener">
                Gemini API terms
              </a>{' '}
              and your company's policy. Counting tokens sends the same content.
            </p>
          ) : status.provider === 'fake' ? (
            <p>
              The fake provider runs inside Contexta: nothing leaves this machine, and no model writes the text. Use it to try the approval
              workflow.
            </p>
          ) : null}
          <p>
            The result is a draft. It becomes the main context only when the Product Manager and the {product.supervisorTitle} both approve
            it.
          </p>
          <div className={styles.noticeActions}>
            <Button variant="primary" size="sm" icon={Sparkles} onClick={generate}>
              Send and generate
            </Button>
            <Button size="sm" onClick={() => setConfirming(false)}>
              Cancel
            </Button>
          </div>
        </section>
      )}

      {startedAt !== undefined && (
        <p className={styles.progress} role="status">
          <LoaderCircle size={14} className={styles.spin} aria-hidden="true" />
          Generating with {status.provider}
          {model} · {Math.max(0, Math.floor((now - startedAt) / 1000))} s. Keep this page open: closing it cancels the generation, and
          nothing is saved.
        </p>
      )}

      {error && !running && <GenerationError error={error} />}
    </div>
  );
}

/** Why a generation failed. Nothing was saved, and the approved main context is unchanged. */
export function GenerationError({ error }: { error: ApiError }) {
  const title = aiErrorTitle[error.code];
  return (
    <div className={styles.error} role="alert">
      <p className={styles.errorTitle}>
        <OctagonAlert size={15} aria-hidden="true" />
        {title ?? 'Generation failed'}
      </p>
      <p>{error.message}</p>
      {error.checks.length > 0 && (
        <>
          <p className={styles.checksIntro}>Checks that failed:</p>
          <ul className={styles.checks}>
            {error.checks.map((c) => (
              <li key={c}>{c}</li>
            ))}
          </ul>
        </>
      )}
      {title && <p className={styles.unchanged}>No draft was saved, and the approved main context is unchanged.</p>}
    </div>
  );
}
