import { History, RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { apiSend, toApiError, type ApiError } from '../../api/client';
import type { AIRun, DataNotice as DataNoticeSizes, DraftRevision, DraftView } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { formatDateTime, formatRelative } from '../../lib/format';
import { plural } from '../../lib/labels';
import { DataNotice } from './DataNotice';
import { GenerationError } from './GenerateMainContext';
import { revisionKindLabel } from './documentText';
import styles from './DraftPage.module.css';

/**
 * Update an outdated open main-context draft (section 4 of
 * docs/05-one-draft-teams-role-scope.md): after the data notice, the AI
 * rewrites only the sections whose sources changed, plus "In short", in a
 * run on the server. Same draft, next revision; approvals are cleared.
 */
export function UpdateDraft({ draft: d, onStarted, running }: { draft: DraftView; onStarted: (run: AIRun) => void; running: boolean }) {
  const { product } = useShell();
  const { actorId } = useActor();
  const [confirming, setConfirming] = useState(false);
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState<ApiError>();
  const notice = d.notice;
  // Measuring an update builds the whole request, so it happens only when the notice opens.
  const sizes = useApi<DataNoticeSizes>(confirming ? `/api/products/${product.id}/generated/${encodeURIComponent(d.id)}/notice` : null, actorId);

  const update = async () => {
    setConfirming(false);
    setStarting(true);
    setError(undefined);
    try {
      onStarted(await apiSend<AIRun>('POST', `/api/products/${product.id}/generated/${encodeURIComponent(d.id)}/update`, { revision: d.revision }));
    } catch (err) {
      setError(toApiError(err));
    } finally {
      setStarting(false);
    }
  };

  if (!d.permissions.canUpdate) {
    return d.permissions.updateReason ? <p className={styles.muted}>{d.permissions.updateReason}</p> : null;
  }
  return (
    <div className={styles.update}>
      {!confirming && (
        <div className={styles.buttons}>
          <Button size="sm" variant="primary" icon={RefreshCw} onClick={() => setConfirming(true)} busy={starting} disabled={running}>
            Update {d.id}
          </Button>
        </div>
      )}
      {confirming && (
        <DataNotice
          title="Before you update"
          headingId="update-notice-title"
          provider={notice?.provider ?? 'the AI provider'}
          model={notice?.model}
          sends={
            <>
              Contexta sends the approved, merged items of {product.name}, its brief and the rules engine's findings, with the sections whose
              sources didn't change as read-only text,
            </>
          }
          request={sizes.data?.update}
          sizePending={sizes.loading}
          sizeError={sizes.error?.message}
          actions={
            <>
              <Button variant="primary" size="sm" icon={RefreshCw} onClick={update}>
                Send and update
              </Button>
              <Button size="sm" onClick={() => setConfirming(false)}>
                Cancel
              </Button>
            </>
          }
        >
          <p>
            The AI rewrites only the sections whose sources changed and "In short"; the other sections are kept exactly. The result is
            revision {d.revision + 1} of {d.id}, and approvals given to revision {d.revision} are cleared.
          </p>
        </DataNotice>
      )}
      {error && <GenerationError error={error} />}
    </div>
  );
}

/** Every revision of the draft, newest first: how it came about, what it changed, its tokens and approvals. */
export function DraftRevisions({ draft: d }: { draft: DraftView }) {
  const revisions = [...d.revisions].reverse();
  return (
    <section className={styles.card} aria-labelledby="draft-revisions-title">
      <h2 id="draft-revisions-title" className={styles.cardTitle}>
        <History size={14} aria-hidden="true" /> Revisions
      </h2>
      {revisions.length === 0 ? (
        <p className={styles.muted}>Revision 1, as generated.</p>
      ) : (
        <ol className={styles.revisions}>
          {revisions.map((r) => (
            <RevisionRow key={r.revision} revision={r} />
          ))}
        </ol>
      )}
    </section>
  );
}

function RevisionRow({ revision: r }: { revision: DraftRevision }) {
  const removed = r.entries.filter((e) => e.action === 'remove');
  const fixed = r.entries.filter((e) => e.action !== 'remove');
  return (
    <li aria-current={r.current || undefined}>
      <div className={styles.revisionHead}>
        <strong>Revision {r.revision}</strong>
        <Badge tone={r.kind === 'generated' ? 'violet' : r.kind === 'fix' ? 'accent' : 'info'}>{revisionKindLabel[r.kind]}</Badge>
        {r.current && <Badge tone="neutral">Current</Badge>}
      </div>
      <p className={styles.muted}>
        <time dateTime={r.at} title={formatDateTime(r.at)}>
          {formatRelative(r.at)}
        </time>{' '}
        by {r.by.name}
        {r.basedOn && <> · from {r.basedOn}</>}
      </p>
      {r.sections.length > 0 && (
        <p>
          {r.kind === 'update' ? 'Rewrote' : 'Written by the AI'}: {r.sections.map((s) => s.title).join(', ')}.
        </p>
      )}
      {r.dropped.length > 0 && <p>No longer covered, so dropped: {r.dropped.map((s) => s.title).join(', ')}.</p>}
      {fixed.length > 0 || removed.length > 0 ? (
        <ul className={styles.revisionEntries}>
          {r.entries.map((e) => (
            <li key={e.ref}>
              <details>
                <summary>
                  <code>{e.ref}</code> {e.action === 'remove' ? 'removed' : e.action === 'fix' ? 'fixed' : 'rewritten'}
                  {e.note && <>: “{e.note}”</>}
                </summary>
                <p className={styles.before}>Before: {e.before.text}</p>
              </details>
            </li>
          ))}
        </ul>
      ) : null}
      {r.generation ? (
        <p className={styles.muted}>
          {r.generation.provider} · {r.generation.model} · {r.generation.promptVersion} · {r.generation.usage.input} tokens in ·{' '}
          {r.generation.usage.output} out · {r.generation.usage.thinking} thinking
        </p>
      ) : (
        <p className={styles.muted}>No AI: {plural(removed.length, 'entry', 'entries')} removed by Contexta.</p>
      )}
      {r.approvals.length > 0 && (
        <p className={styles.muted}>Approved by {r.approvals.map((a) => `${a.person.name} (${a.asLabel})`).join(' and ')}.</p>
      )}
    </li>
  );
}
