import { FileSearch, ShieldAlert, Sparkles, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router';
import type { ActiveVersion, AIRun, DraftView, MainContext } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { ButtonLink } from '../../components/ui/Button';
import { ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatDateTime, formatRelative } from '../../lib/format';
import {
  aiDocumentCopy,
  approverNames,
  documentLabel,
  draftLabelText,
  draftLabelTone,
  identityNote,
  openDraftDetail,
} from '../generated/documentText';
import { RunStatus, useRun } from '../generated/AIRunStatus';
import { GenerateMainContext } from '../generated/GenerateMainContext';
import { GeneratedDocument } from '../generated/GeneratedDocument';
import styles from './AIMainContext.module.css';

function draftPath(productId: string, draftId: string) {
  return `/p/${productId}/generated/${encodeURIComponent(draftId)}`;
}

/** When a failed run's provider said to try again, as a time in ms. */
function retryAfter(run: AIRun | undefined): number | undefined {
  const seconds = run?.error?.retryAfterSeconds;
  return seconds && run?.endedAt ? new Date(run.endedAt).getTime() + seconds * 1000 : undefined;
}

/**
 * The status of the AI-written main context: its active version (or None),
 * the newest draft when it isn't approved, the running or latest run, and
 * Generate for the Product Manager and the supervisor. Status is computed on
 * every read; content changes only when someone generates and both leads
 * approve. A run continues when the page is left; onChanged reloads the
 * Overview when it ends, and the person who started it here sees its draft.
 */
export function DocumentStatus({ mainContext: mc, onChanged }: { mainContext: MainContext; onChanged?: () => void }) {
  const { product, isLead } = useShell();
  const navigate = useNavigate();
  const [startedHere, setStartedHere] = useState<string>();
  const [run, setRun] = useRun(product.id, mc.run, (ended) => {
    if (ended.state === 'done' && ended.result && ended.id === startedHere) {
      navigate(draftPath(product.id, ended.result.draft));
      return;
    }
    onChanged?.();
  });
  const active = mc.active ?? null;
  const open = mc.openDraft ?? null;
  const label = documentLabel(active);

  return (
    <section className={styles.status} aria-labelledby="ai-main-context-title">
      <div className={styles.row}>
        <h3 id="ai-main-context-title" className={styles.rowLabel}>
          <Sparkles size={14} aria-hidden="true" />
          AI-written main context
        </h3>
        <Badge tone={label.tone}>{label.text}</Badge>
        {active ? (
          <Link to={draftPath(product.id, active.draft)} className={styles.draftId}>
            {active.draft}
          </Link>
        ) : (
          <span className={styles.detail}>(rules-engine view): no version has been approved yet.</span>
        )}
      </div>
      {active && !active.freshness.current && (
        <p className={styles.reasons}>
          <TriangleAlert size={13} aria-hidden="true" />
          Affected by: {active.freshness.reasons.join('; ')}
        </p>
      )}

      {open && (
        <div className={styles.row}>
          <span className={styles.rowLabel}>
            Newest draft{' '}
            <Link to={draftPath(product.id, open.draft)} className={styles.draftId}>
              {open.draft}
            </Link>
          </span>
          <Badge tone={draftLabelTone[open.label]}>{draftLabelText[open.label]}</Badge>
          <span className={styles.detail}>{openDraftDetail(open)}</span>
          <ButtonLink to={draftPath(product.id, open.draft)} size="sm" icon={FileSearch}>
            Review draft
          </ButtonLink>
        </div>
      )}
      {open?.label === 'waiting_for_approval' && (
        <p className={styles.identity}>
          <ShieldAlert size={13} aria-hidden="true" />
          {identityNote}
        </p>
      )}

      <p className={styles.copy}>{aiDocumentCopy}</p>
      {run && run.state !== 'done' && (
        <RunStatus
          run={run}
          productId={product.id}
          onCanceled={(canceled) => {
            setRun(canceled);
            onChanged?.();
          }}
        />
      )}
      {isLead && mc.generate && (
        <GenerateMainContext
          status={mc.generate}
          running={run?.state === 'running' || mc.generate.running}
          retryAfter={retryAfter(run)}
          onStarted={(started) => {
            setStartedHere(started.id);
            setRun(started);
          }}
        />
      )}
    </section>
  );
}

/** The active version, exactly as approved, with the parts the rules engine wrote marked as such. */
export function ApprovedMainContext({ active }: { active: ActiveVersion }) {
  const { product, membership } = useShell();
  const { actorId } = useActor();
  // Drafts and versions are for product members, like exports.
  const { data, error, loading, reload } = useApi<DraftView>(
    membership ? `/api/products/${product.id}/generated/${encodeURIComponent(active.draft)}` : null,
    actorId,
  );
  const label = documentLabel(active);

  return (
    <div className={styles.approved}>
      <div className={styles.row}>
        <Badge tone="violet" icon={Sparkles}>
          AI-written · approved
        </Badge>
        <Badge tone={label.tone}>{label.text}</Badge>
        <span className={styles.detail}>
          <Link to={draftPath(product.id, active.draft)} className={styles.draftId}>
            {active.draft}
          </Link>{' '}
          · approved by {approverNames(active.approvals)}{' '}
          <time dateTime={active.approvedAt} title={formatDateTime(active.approvedAt)}>
            {formatRelative(active.approvedAt)}
          </time>{' '}
          · {active.writtenBy}
        </span>
      </div>
      {!active.freshness.current && (
        <p className={styles.outdated} role="note">
          <TriangleAlert size={15} aria-hidden="true" />
          <span>
            <strong>Outdated:</strong> {active.freshness.reasons.join('; ')}. Approved context changed after this version was generated.
            Generate a new version when needed; until it is approved, this one stays active.
          </span>
        </p>
      )}
      <p className={styles.identity}>
        <ShieldAlert size={13} aria-hidden="true" />
        {identityNote}
      </p>
      {!membership ? (
        <p className={styles.detail}>
          Only members of {product.name} can read the approved main context. The rules-engine view is open to everyone.
        </p>
      ) : loading ? (
        <LoadingState label={`Loading ${active.draft}…`} />
      ) : error ? (
        <ErrorState title={`${active.draft} could not be loaded`} message={error.message} onRetry={reload} />
      ) : (
        data && <GeneratedDocument draft={data} />
      )}
    </div>
  );
}
