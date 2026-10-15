import { CircleCheck, GitMerge, GitMergeConflict, GitPullRequest, Undo2 } from 'lucide-react';
import { useState } from 'react';
import { Link } from 'react-router';
import { apiSend } from '../../api/client';
import type { ContributionDetail, ContributionSummary, MainContext, MergeResult } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { PlatformBadges } from '../../components/items/Platforms';
import { useShell } from '../../components/layout/shellContext';
import { Badge } from '../../components/ui/Badge';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { FormError } from '../../components/ui/Field';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatRelative } from '../../lib/format';
import { categoryLabel, plural } from '../../lib/labels';
import { SendBackForm, mergedVersion } from '../reviews/MergeActions';
import styles from './SupervisorPage.module.css';

/** Route: /p/:productId/supervisor. Only the product's supervisor merges into main. */
export function SupervisorPage() {
  const { product, isSupervisor } = useShell();
  if (!isSupervisor) {
    return (
      <EmptyState
        icon={GitMerge}
        title={`The Supervisor panel is for ${product.supervisor.name}`}
        message={`Only the ${product.supervisorTitle} of ${product.name} merges approved contributions into main. You can follow contributions that are waiting for the merge in the Review Queue.`}
        action={
          <ButtonLink to={`/p/${product.id}/reviews?view=merge`} icon={GitPullRequest}>
            Approved, awaiting merge
          </ButtonLink>
        }
      />
    );
  }
  return <SupervisorPanel />;
}

function SupervisorPanel() {
  const { product, refreshProduct } = useShell();
  const { actorId } = useActor();
  const contributions = useApi<{ contributions: ContributionSummary[] }>(`/api/products/${product.id}/contributions`, actorId);
  const mainContext = useApi<MainContext>(`/api/products/${product.id}/main-context`);
  const [notice, setNotice] = useState<string>();
  const mergeAll = useSubmit();

  const all = contributions.data?.contributions ?? [];
  const ready = all
    .filter((c) => c.status === 'awaiting_merge')
    .sort((a, b) => (a.decidedAt ?? a.updatedAt).localeCompare(b.decidedAt ?? b.updatedAt));
  const conflicting = ready.filter((c) => c.mergeConflict);
  const myReviews = all.filter((c) => c.status === 'pending_review' && c.reviewer?.id === actorId);

  const changed = (message: string) => {
    setNotice(message);
    mergeAll.clearError();
    contributions.refresh();
    mainContext.refresh();
    refreshProduct();
  };
  const onMergeAll = async () => {
    setNotice(undefined);
    const result = await mergeAll.run(() => apiSend<MergeResult>('POST', `/api/products/${product.id}/contributions/merge-all`));
    if (result) {
      changed(
        `Merged ${plural(result.merged.length, 'contribution', 'contributions')} into main. The main context is now at revision ${result.mainContextRevision}.`,
      );
    }
  };

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Supervisor panel"
        description={`Approved contributions wait here until you merge them into main. Merging makes them official context and regenerates the main context. As ${product.supervisorTitle}, only you can merge.`}
      />
      {notice && (
        <p className={styles.notice} role="status">
          <CircleCheck size={16} aria-hidden="true" />
          {notice}
        </p>
      )}

      {contributions.loading ? (
        <LoadingState label="Loading approved contributions…" />
      ) : contributions.error ? (
        <ErrorState title="Contributions could not be loaded" message={contributions.error.message} onRetry={contributions.reload} />
      ) : (
        <>
          <Card
            title="Ready to merge"
            description={`Approved by their reviewers and waiting to enter main: ${plural(ready.length, 'contribution', 'contributions')}.`}
            actions={
              ready.length > 0 && (
                <Button
                  variant="primary"
                  icon={GitMerge}
                  onClick={onMergeAll}
                  busy={mergeAll.submitting}
                  disabled={conflicting.length > 0}
                >
                  Merge all ({ready.length})
                </Button>
              )
            }
          >
            {conflicting.length > 0 && (
              <p className={styles.hint}>
                Merge all is unavailable while {plural(conflicting.length, 'contribution conflicts', 'contributions conflict')} with main.
                Send {conflicting.length === 1 ? 'it' : 'them'} back, or merge the others one at a time.
              </p>
            )}
            <FormError message={mergeAll.error?.message} />
            {ready.length === 0 ? (
              <EmptyState
                compact
                icon={GitMerge}
                title="Nothing to merge"
                message="Contributions appear here once their reviewer approves them."
              />
            ) : (
              <ul className={styles.list}>
                {ready.map((c) => (
                  <MergeRow key={c.id} contribution={c} onChanged={changed} />
                ))}
              </ul>
            )}
          </Card>

          <div className={styles.columns}>
            <Card
              title="Waiting for your review"
              description="Technical context, and anything else routed to you."
              actions={<Link to={`/p/${product.id}/reviews`}>Review queue</Link>}
            >
              {myReviews.length === 0 ? (
                <EmptyState compact title="Nothing to review" message="Contributions routed to you appear here." />
              ) : (
                <ul className={styles.list}>
                  {myReviews.map((c) => (
                    <li key={c.id} className={styles.row}>
                      <ContributionHeading contribution={c} />
                      <p className={styles.meta}>
                        {c.contributor.name} ({c.contributor.roleName})
                        {c.submittedAt && <> · submitted {formatRelative(c.submittedAt)}</>}
                      </p>
                    </li>
                  ))}
                </ul>
              )}
            </Card>
            <ContextHealth mainContext={mainContext.data} error={mainContext.error?.message} />
          </div>
        </>
      )}
    </div>
  );
}

function ContributionHeading({ contribution: c }: { contribution: ContributionSummary }) {
  const { product } = useShell();
  return (
    <Link to={`/p/${product.id}/reviews/${c.id}`} className={styles.title}>
      <span className={styles.ids}>
        {c.id} · {c.itemId}
      </span>
      {c.title || 'Untitled'}
    </Link>
  );
}

function MergeRow({ contribution: c, onChanged }: { contribution: ContributionSummary; onChanged: (message: string) => void }) {
  const { product } = useShell();
  const [sendingBack, setSendingBack] = useState(false);
  const merge = useSubmit();

  const onMerge = async () => {
    const result = await merge.run(() =>
      apiSend<ContributionDetail>('POST', `/api/products/${product.id}/contributions/${encodeURIComponent(c.id)}/merge`),
    );
    if (result) onChanged(`Merged ${c.id}. ${c.itemId} v${mergedVersion(c)} is now in main and the main context was regenerated.`);
  };

  return (
    <li className={styles.row} data-conflict={c.mergeConflict ? true : undefined}>
      <div className={styles.rowTop}>
        <div className={styles.rowMain}>
          <ContributionHeading contribution={c} />
          <p className={styles.meta}>
            <PlatformBadges platforms={c.platforms} showShared /> <CategoryIcon category={c.category} size={13} /> {categoryLabel[c.category]}{' '}
            · {c.kind === 'update' ? `revision of v${c.baseVersion}` : 'new item'} · by {c.contributor.name}
            {c.decidedBy && (
              <>
                {' '}
                · approved by {c.decidedBy.name}
                {c.decidedAt && <> {formatRelative(c.decidedAt)}</>}
              </>
            )}
          </p>
          {c.mergeConflict && (
            <p className={styles.conflict}>
              <GitMergeConflict size={14} aria-hidden="true" />
              {c.mergeConflict}
            </p>
          )}
        </div>
        <div className={styles.rowActions}>
          {c.mergeConflict ? (
            <Badge tone="warn" icon={GitMergeConflict} title="Main changed since this contribution was approved.">
              Conflict
            </Badge>
          ) : (
            <Badge tone="ok" icon={CircleCheck} title="Can be merged into main as it is.">
              Ready
            </Badge>
          )}
          <Button
            size="sm"
            variant="primary"
            icon={GitMerge}
            onClick={onMerge}
            busy={merge.submitting}
            disabled={Boolean(c.mergeConflict)}
            aria-label={`Merge ${c.id}`}
          >
            Merge
          </Button>
          <Button
            size="sm"
            icon={Undo2}
            onClick={() => setSendingBack((open) => !open)}
            aria-expanded={sendingBack}
            aria-label={`Send back ${c.id}`}
          >
            Send back
          </Button>
        </div>
      </div>
      <FormError message={merge.error?.message} />
      {sendingBack && (
        <SendBackForm
          productId={product.id}
          contribution={c}
          onSent={() => onChanged(`Sent ${c.id} back to ${c.contributor.name}.`)}
          onCancel={() => setSendingBack(false)}
        />
      )}
    </li>
  );
}

/** Conflicts, stale relationships and gaps in the current main context. */
function ContextHealth({ mainContext: mc, error }: { mainContext: MainContext | undefined; error?: string }) {
  const { product } = useShell();
  const groups = mc
    ? [
        {
          label: 'Conflicting decisions',
          notes: mc.conflicts.map((cf) => ({
            key: cf.key,
            text: `${cf.key}: ${cf.claims.map((cl) => `${cl.itemId} says ${cl.value}`).join(', ')}`,
          })),
        },
        {
          label: 'Stale relationships',
          notes: mc.staleLinks.map((l) => ({ key: `${l.from}-${l.type}-${l.to}`, text: l.staleReason ?? `${l.from} → ${l.to}` })),
        },
        { label: 'Gaps', notes: mc.gaps.map((g, i) => ({ key: `${g.kind}-${i}`, text: g.message })) },
      ]
    : [];
  return (
    <Card
      title="Context health"
      description={mc ? `Main context revision ${mc.revision}.` : undefined}
      actions={<Link to={`/p/${product.id}/overview`}>Overview</Link>}
    >
      {error ? (
        <FormError message={error} />
      ) : !mc ? (
        <LoadingState label="Loading the main context…" />
      ) : (
        <dl className={styles.health}>
          {groups.map((g) => (
            <div key={g.label} className={styles.healthGroup}>
              <dt>
                {g.label} <span className={styles.healthCount}>{g.notes.length}</span>
              </dt>
              {g.notes.length === 0 ? (
                <dd className={styles.meta}>None.</dd>
              ) : (
                g.notes.slice(0, 3).map((n) => <dd key={n.key}>{n.text}</dd>)
              )}
              {g.notes.length > 3 && <dd className={styles.meta}>and {g.notes.length - 3} more</dd>}
            </div>
          ))}
        </dl>
      )}
    </Card>
  );
}
