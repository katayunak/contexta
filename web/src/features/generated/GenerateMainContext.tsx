import { OctagonAlert, Sparkles } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { apiSend, toApiError, type ApiError } from '../../api/client';
import type { AIRun, GenerateStatus } from '../../api/types';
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
export function useTicker(active: boolean): [number, (now: number) => void] {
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
 * shows what will be sent where before anything is sent, starts a run on
 * the server (onStarted gets it; the panel follows it), and says why a
 * request was refused. A new draft opens for review; nothing is approved
 * automatically.
 */
export function GenerateMainContext({
  status,
  running,
  retryAfter,
  onStarted,
}: {
  status: GenerateStatus;
  /** A run is running for the product. */
  running: boolean;
  /** When the provider said to try again after a failed run, as a time in ms. */
  retryAfter?: number;
  onStarted: (run: AIRun) => void;
}) {
  const { product } = useShell();
  const [confirming, setConfirming] = useState(false);
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState<ApiError>();
  const [now, setNow] = useTicker(retryAfter !== undefined && retryAfter > Date.now());
  useEffect(() => {
    if (retryAfter) setNow(Date.now()); // count down from now, not from an older tick
  }, [retryAfter, setNow]);

  const waitSeconds = retryAfter ? Math.max(0, Math.ceil((retryAfter - now) / 1000)) : 0;

  const generate = async () => {
    setConfirming(false);
    setError(undefined);
    setStarting(true);
    try {
      onStarted(await apiSend<AIRun>('POST', `/api/products/${product.id}/main-context/drafts`));
    } catch (err) {
      setError(toApiError(err));
    } finally {
      setStarting(false);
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
          disabled={!status.allowed || running || waitSeconds > 0 || confirming}
          busy={starting}
        >
          Generate main context
        </Button>
        {!status.allowed && !running && status.reason && <p className={styles.reason}>{status.reason}</p>}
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

      {error && <GenerationError error={error} />}
    </div>
  );
}

/**
 * Why a generation failed or was refused. Nothing was saved, and the
 * approved main context is unchanged. context says when and after how many
 * tries, for a run.
 */
export function GenerationError({ error, context }: { error: ApiError; context?: ReactNode }) {
  const title = aiErrorTitle[error.code];
  return (
    <div className={styles.error} role="alert">
      <p className={styles.errorTitle}>
        <OctagonAlert size={15} aria-hidden="true" />
        {title ?? 'Generation failed'}
      </p>
      <p>{error.message}</p>
      {context && <p className={styles.unchanged}>{context}</p>}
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
      {(title || context) && <p className={styles.unchanged}>Nothing was saved, and the approved main context is unchanged.</p>}
    </div>
  );
}
