import { Archive, CircleCheck, GitBranch, GitMerge, GitMergeConflict, GitPullRequest, Link2, Undo2 } from 'lucide-react';
import { useState } from 'react';
import { Link } from 'react-router';
import { apiSend } from '../../api/client';
import type { ContributionDetail, ContributionSummary, FeatureDetail, FeatureSummary, MainContext, MergeResult } from '../../api/types';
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
import { confirmationsText, featureKindLabel, featureProgress } from '../branches/featureText';
import { DraftsAwaitingApproval } from '../generated/DraftsAwaitingApproval';
import { SendBackForm, mergedVersion } from '../reviews/MergeActions';
import styles from './SupervisorPage.module.css';

/**
 * Route: /p/:productId/supervisor. Each group of context has a supervisor
 * who merges it into main: the Product Manager the product group, the
 * Engineering Manager every other group. Each sees their own group with its
 * actions; the other group is listed, read-only.
 */
export function SupervisorPage() {
  const { product, isLead } = useShell();
  if (!isLead) {
    return (
      <EmptyState
        icon={GitMerge}
        title={`The Supervisor panel is for ${product.productManager.name} and ${product.supervisor.name}`}
        message={`The Product Manager merges product context into main, and the ${product.supervisorTitle} merges everything else. You can follow contributions that are waiting for the merge in the Review Queue.`}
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
  const { product, refreshProduct, isProductManager, isSupervisor } = useShell();
  const { actorId } = useActor();
  const contributions = useApi<{ contributions: ContributionSummary[] }>(`/api/products/${product.id}/contributions`, actorId);
  const mainContext = useApi<MainContext>(`/api/products/${product.id}/main-context`);
  const features = useApi<{ features: FeatureSummary[] }>(`/api/products/${product.id}/features`);
  const [notice, setNotice] = useState<string>();
  const mergeAll = useSubmit();

  const all = contributions.data?.contributions ?? [];
  const awaiting = all
    .filter((c) => c.status === 'awaiting_merge' && !c.feature)
    .sort((a, b) => (a.decidedAt ?? a.updatedAt).localeCompare(b.decidedAt ?? b.updatedAt));
  // The acting supervisor merges their own group; the other group's contributions are only listed.
  const ready = awaiting.filter((c) => c.merger?.id === actorId);
  const otherGroup = awaiting.filter((c) => c.merger?.id !== actorId);
  const conflicting = ready.filter((c) => c.mergeConflict);
  const undecided = ready.filter((c) => !c.mergeConflict && c.undecidedRelations > 0);
  const myReviews = all.filter((c) => c.status === 'pending_review' && c.reviewer?.id === actorId);

  const changed = (message: string) => {
    setNotice(message);
    mergeAll.clearError();
    contributions.refresh();
    mainContext.refresh();
    features.refresh();
    refreshProduct();
  };
  const onMergeAll = async () => {
    setNotice(undefined);
    const result = await mergeAll.run(() => apiSend<MergeResult>('POST', `/api/products/${product.id}/contributions/merge-all`));
    if (result) {
      changed(
        `Merged ${plural(result.merged.length, 'contribution', 'contributions')} into main. The main context is now at revision ${result.mainContextRevision}.` +
          (result.leftAlone.length > 0
            ? ` ${plural(result.leftAlone.length, 'contribution', 'contributions')} of the other group ${result.leftAlone.length === 1 ? 'was' : 'were'} left for its supervisor.`
            : ''),
      );
    }
  };
  const myGroup = isProductManager && isSupervisor
    ? 'every group of context'
    : isProductManager
      ? 'product context (goals, users, scope, business rules, decisions, acceptance criteria and UI/UX)'
      : 'every group except product context';

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Supervisor panel"
        description={`Approved contributions wait here until their group's supervisor merges them into main. You merge ${myGroup}; the other group is listed, read-only. Merging makes them official context, and the rules engine recalculates the main context.`}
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
            description={`Approved contributions to main that you merge: ${plural(ready.length, 'contribution', 'contributions')}. Feature branches are merged as a whole below.`}
            actions={
              ready.length > 0 && (
                <Button
                  variant="primary"
                  icon={GitMerge}
                  onClick={onMergeAll}
                  busy={mergeAll.submitting}
                  disabled={conflicting.length > 0 || undecided.length > 0}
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
            {undecided.length > 0 && (
              <p className={styles.hint}>
                Merge all is unavailable while {plural(undecided.length, 'contribution has', 'contributions have')} relationships waiting for a
                decision. Accept or reject them on the contribution, or merge the others one at a time.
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

          {otherGroup.length > 0 && <OtherGroup contributions={otherGroup} />}

          <DraftsAwaitingApproval />

          <FeatureBranches features={features.data?.features} error={features.error?.message} onChanged={changed} />

          <div className={styles.columns}>
            <Card
              title="Waiting for your review"
              description="Context routed to you for review."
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
    if (result) onChanged(`Merged ${c.id}. ${c.itemId} v${mergedVersion(c)} is now in main and the rules engine recalculated the main context.`);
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
          ) : c.undecidedRelations > 0 ? (
            <Link to={`/p/${product.id}/reviews/${c.id}`} className={styles.decide}>
              <Badge tone="violet" icon={Link2} title="Accept or reject the relationships Contexta found before merging.">
                {plural(c.undecidedRelations, 'relationship', 'relationships')} to decide
              </Badge>
            </Link>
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
            disabled={Boolean(c.mergeConflict) || c.undecidedRelations > 0}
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

/** Open feature branches: what each would bring to main and what blocks it. */
function FeatureBranches({
  features,
  error,
  onChanged,
}: {
  features: FeatureSummary[] | undefined;
  error?: string;
  onChanged: (message: string) => void;
}) {
  const { product } = useShell();
  const open = (features ?? []).filter((f) => f.status === 'open');
  return (
    <Card
      title="Feature branches"
      description="Each open feature merges as a whole: every changed item once, as its next version."
      actions={<Link to={`/p/${product.id}/features`}>All feature branches</Link>}
    >
      {error ? (
        <FormError message={error} />
      ) : !features ? (
        <LoadingState label="Loading feature branches…" />
      ) : open.length === 0 ? (
        <EmptyState compact icon={GitBranch} title="No open feature branches" message="Feature branches the team starts appear here." />
      ) : (
        <ul className={styles.list}>
          {open.map((f) => (
            <FeatureRow key={f.id} feature={f} onChanged={onChanged} />
          ))}
        </ul>
      )}
    </Card>
  );
}

function FeatureRow({ feature: f, onChanged }: { feature: FeatureSummary; onChanged: (message: string) => void }) {
  const { product } = useShell();
  const [confirmClose, setConfirmClose] = useState(false);
  const action = useSubmit();
  const { canMerge, mergesNow, canClose } = f.permissions;
  const blockers = [
    f.openWork > 0 && `${f.openWork} in progress`,
    f.conflicts > 0 && plural(f.conflicts, 'conflict with main', 'conflicts with main'),
    f.changedItems === 0 && 'no approved changes yet',
  ].filter(Boolean);

  const run = async (kind: 'merge' | 'close') => {
    const result = await action.run(() =>
      apiSend<FeatureDetail>('POST', `/api/products/${product.id}/features/${encodeURIComponent(f.id)}/${kind}`),
    );
    if (result) {
      onChanged(
        kind === 'close'
          ? `Closed ${f.name}. Its work was archived and nothing reached main.`
          : result.status === 'merged'
            ? `Merged ${f.name} into main: ${plural(result.changedItems, 'item', 'items')} changed.`
            : `Confirmed the merge of ${f.name}. ${confirmationsText(result)}.`,
      );
    }
  };

  return (
    <li className={styles.row} data-conflict={f.conflicts > 0 ? true : undefined}>
      <div className={styles.rowTop}>
        <div className={styles.rowMain}>
          <Link to={`/p/${product.id}/features/${f.id}`} className={styles.title}>
            <GitBranch size={15} aria-hidden="true" />
            {f.name}
          </Link>
          <p className={styles.meta}>
            {featureKindLabel[f.kind]} · {featureProgress(f)} · {plural(f.changedItems, 'item', 'items')} changed · started by {f.createdBy.name}
          </p>
          {f.confirmations.length > 0 && <p className={styles.meta}>Merge: {confirmationsText(f)}</p>}
          {blockers.length > 0 && (
            <p className={styles.conflict}>
              <GitMergeConflict size={14} aria-hidden="true" />
              Can't be merged yet: {blockers.join(', ')}.
            </p>
          )}
        </div>
        <div className={styles.rowActions}>
          <Button
            size="sm"
            variant="primary"
            icon={GitMerge}
            onClick={() => run('merge')}
            busy={action.submitting}
            disabled={!canMerge}
            aria-label={`${mergesNow || !canMerge ? 'Merge' : 'Confirm merge of'} feature ${f.name}`}
          >
            {mergesNow || !canMerge ? 'Merge feature' : 'Confirm merge'}
          </Button>
          {canClose && (
            <Button size="sm" variant="ghost" icon={Archive} onClick={() => setConfirmClose(true)} aria-label={`Close feature ${f.name}`}>
              Close
            </Button>
          )}
        </div>
      </div>
      {confirmClose && (
        <div className={styles.confirm}>
          <p>Close {f.name}? Its work in progress, including approved changes, is archived. Nothing reaches main.</p>
          <div className={styles.rowActions}>
            <Button size="sm" variant="danger" icon={Archive} onClick={() => run('close')} busy={action.submitting}>
              Close feature branch
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setConfirmClose(false)} disabled={action.submitting}>
              Cancel
            </Button>
          </div>
        </div>
      )}
      <FormError message={action.error?.message} />
    </li>
  );
}

/** Approved contributions of the other group: its supervisor merges them. */
function OtherGroup({ contributions }: { contributions: ContributionSummary[] }) {
  return (
    <Card
      title="The other group's contributions"
      description="Approved contributions that the other supervisor merges. You can read them; only their supervisor merges or sends them back."
    >
      <ul className={styles.list}>
        {contributions.map((c) => (
          <li key={c.id} className={styles.row}>
            <ContributionHeading contribution={c} />
            <p className={styles.meta}>
              <CategoryIcon category={c.category} size={13} /> {categoryLabel[c.category]} · by {c.contributor.name}
              {c.merger && <> · merged by {c.merger.name}{c.merger.roleName && ` (${c.merger.roleName})`}</>}
            </p>
          </li>
        ))}
      </ul>
    </Card>
  );
}
