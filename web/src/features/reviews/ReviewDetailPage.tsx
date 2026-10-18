import { CircleCheck, GitMerge, GitMergeConflict, GitPullRequestDraft, Link2, Pencil, RotateCcw, Undo2, Waypoints } from 'lucide-react';
import { useState } from 'react';
import { Link, useParams } from 'react-router';
import { apiSend } from '../../api/client';
import type { ContributionDetail, ItemFields, ReviewDecision } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { FeatureBadge } from '../../components/items/FeatureBadge';
import { ItemLink } from '../../components/items/ItemLink';
import { capabilityName } from '../../components/items/CapabilityOptions';
import { PlatformBadges } from '../../components/items/Platforms';
import { ContributionStatusBadge, EpistemicBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { Avatar } from '../../components/ui/Avatar';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { FormError } from '../../components/ui/Field';
import { Markdown } from '../../components/ui/Markdown';
import { ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatDateTime, formatRelative } from '../../lib/format';
import { categoryLabel, decisionLabel, lifecycleLabel, outgoingRelationLabel, platformLabel, plural } from '../../lib/labels';
import { MergeActions, mergedVersion, type MergeOutcome } from './MergeActions';
import { RelationshipDecisions } from './RelationshipDecisions';
import { AssignReviewer, ReviewActions } from './ReviewActions';
import styles from './ReviewDetailPage.module.css';

export function ReviewDetailPage() {
  const { contributionId = '' } = useParams();
  const { product, refreshProduct } = useShell();
  const { actorId } = useActor();
  const { data, error, loading, reload } = useApi<ContributionDetail>(
    `/api/products/${product.id}/contributions/${encodeURIComponent(contributionId)}`,
    actorId,
  );
  const [override, setOverride] = useState<ContributionDetail>();
  /** What the acting person just did on this page, to confirm it. */
  const [outcome, setOutcome] = useState<ReviewDecision | MergeOutcome>();
  const archive = useSubmit();

  if (loading) return <LoadingState label="Loading contribution…" />;
  if (error) return <ErrorState title="The contribution could not be loaded" message={error.message} onRetry={reload} />;
  const c = override && override.id === data?.id ? override : data;
  if (!c) return null;

  const onChanged = (result: ContributionDetail, done?: ReviewDecision | MergeOutcome) => {
    setOverride(result);
    setOutcome(done);
    refreshProduct();
  };
  const onArchive = async () => {
    const result = await archive.run(() => apiSend<ContributionDetail>('POST', `/api/products/${product.id}/contributions/${c.id}/archive`));
    if (result) onChanged(result);
  };

  return (
    <article className={styles.page} aria-labelledby="contribution-title">
      <header className={styles.header}>
        <p className={styles.kind}>
          <GitPullRequestDraft size={15} aria-hidden="true" />
          {c.id} · {c.kind === 'update' ? `Revision of ${c.itemId} v${c.baseVersion}` : `New item ${c.itemId}`}
        </p>
        <h1 id="contribution-title">{c.title || 'Untitled'}</h1>
        <div className={styles.headerMeta}>
          <ContributionStatusBadge status={c.status} />
          <PlatformBadges platforms={c.item.platforms} showShared />
          {c.feature && <FeatureBadge feature={c.feature} />}
          <span className={styles.person}>
            <Avatar person={c.contributor} size={22} /> {c.contributor.name}
            <span className={styles.muted}>as {c.contributor.roleName}</span>
          </span>
          {c.reviewer && (
            <span className={styles.person}>
              Reviewer: <Avatar person={c.reviewer} size={22} /> {c.reviewer.name}
              <span className={styles.muted}>{c.reviewerReason}</span>
            </span>
          )}
          <span className={styles.muted}>{c.pullRequest ? `PR #${c.pullRequest.number}` : 'Local storage · no pull request'}</span>
        </div>
        <div className={styles.headerActions}>
          {c.permissions.canEdit && (
            <ButtonLink to={`/p/${product.id}/contribute/${c.id}`} icon={Pencil} size="sm" variant="primary">
              Edit
            </ButtonLink>
          )}
          {c.kind === 'update' && (
            <ButtonLink to={`/p/${product.id}/impact?contribution=${c.id}`} icon={Waypoints} size="sm">
              View impact
            </ButtonLink>
          )}
          {c.permissions.canArchive && (
            <Button size="sm" variant="ghost" onClick={onArchive} busy={archive.submitting}>
              Archive contribution
            </Button>
          )}
        </div>
        <FormError message={archive.error?.message} />
      </header>

      {outcome === 'approve' && c.status === 'awaiting_merge' && (
        <div className={styles.banner} data-tone="ok" role="status">
          <CircleCheck size={16} aria-hidden="true" />
          {c.feature ? (
            <p>
              Approved. {c.itemId} is now part of the context of <Link to={`/p/${product.id}/features/${c.feature.id}`}>{c.feature.name}</Link>.
              It reaches main when {product.supervisor.name} merges the feature.
            </p>
          ) : (
            <p>
              Approved. {c.itemId} now waits for {product.supervisor.name} to merge it into main. Nothing changes in the official context
              until then.
            </p>
          )}
        </div>
      )}
      {outcome === 'merged' && c.status === 'approved' && (
        <div className={styles.banner} data-tone="ok" role="status">
          <CircleCheck size={16} aria-hidden="true" />
          <p>
            Merged. <ItemLink id={c.itemId} title={c.title} /> v{mergedVersion(c)} is now official context, and the rules engine recalculated the{' '}
            <Link to={`/p/${product.id}/overview`}>main context</Link>.
          </p>
        </div>
      )}
      {outcome === 'sent_back' && c.status === 'changes_requested' && (
        <div className={styles.banner} data-tone="ok" role="status">
          <Undo2 size={16} aria-hidden="true" />
          <p>Sent back to {c.contributor.name} with your feedback. Nothing was merged.</p>
        </div>
      )}
      {c.status === 'awaiting_merge' && !c.permissions.canSendBack && outcome !== 'approve' && (
        <div className={styles.banner} data-tone="info" role="note">
          <GitMerge size={16} aria-hidden="true" />
          {c.feature ? (
            <p>
              Approved{c.decidedBy && <> by {c.decidedBy.name}</>} in feature branch{' '}
              <Link to={`/p/${product.id}/features/${c.feature.id}`}>{c.feature.name}</Link>. It is part of the feature's context and
              reaches main when {product.supervisor.name}, the {product.supervisorTitle}, merges the feature.
            </p>
          ) : (
            <p>
              Approved{c.decidedBy && <> by {c.decidedBy.name}</>}. Waiting for {product.supervisor.name}, the {product.supervisorTitle}, to
              merge it into main. This content is not part of the official context yet.
            </p>
          )}
        </div>
      )}
      {c.status === 'awaiting_merge' && c.mergeConflict && (
        <div className={styles.banner} data-tone="warn" role="note">
          <GitMergeConflict size={16} aria-hidden="true" />
          <p>
            Conflicts with main: {c.mergeConflict}. It cannot be merged until {product.supervisor.name} sends it back and the contributor
            updates it.
          </p>
        </div>
      )}
      {c.undecidedRelations > 0 && (c.status === 'awaiting_merge' || c.status === 'pending_review') && (
        <div className={styles.banner} data-tone="violet" role="note">
          <Link2 size={16} aria-hidden="true" />
          <p>
            {plural(c.undecidedRelations, 'relationship Contexta found waits', 'relationships Contexta found wait')} for{' '}
            {product.productManager.name} or {product.supervisor.name} to accept or reject{' '}
            {c.undecidedRelations === 1 ? 'it' : 'them'}. It cannot be merged until then.
          </p>
        </div>
      )}
      {c.status === 'pending_review' && !c.permissions.canReview && (
        <div className={styles.banner} data-tone="violet" role="note">
          <GitPullRequestDraft size={16} aria-hidden="true" />
          <p>
            Waiting for {c.reviewer?.name}. Only the assigned reviewer can approve, reject or request changes. This content is not part of
            the official context.
          </p>
        </div>
      )}
      {c.outdated && c.status !== 'awaiting_merge' && (
        <div className={styles.banner} data-tone="warn" role="note">
          <RotateCcw size={16} aria-hidden="true" />
          <p>
            {c.itemId} changed to v{c.currentVersion} after this revision was written against v{c.baseVersion}. It cannot be approved until the
            contributor rebases it.
          </p>
        </div>
      )}

      <div className={styles.columns}>
        <div className={styles.main}>
          {c.permissions.canDecideRelations && c.undecidedRelations > 0 && (
            <RelationshipDecisions product={product} contribution={c} onChanged={(r) => onChanged(r)} />
          )}
          {c.kind === 'update' && c.baseItem && <ChangesCard before={c.baseItem} after={c.item} contribution={c} />}
          <ProposedContent item={c.item} contribution={c} />
          {!(c.permissions.canDecideRelations && c.undecidedRelations > 0) && (
            <RelationshipDecisions product={product} contribution={c} onChanged={(r) => onChanged(r)} />
          )}
        </div>
        <div className={styles.aside}>
          {c.permissions.canReview && <ReviewActions product={product} contribution={c} onDecided={onChanged} />}
          {c.permissions.canSendBack && <MergeActions product={product} contribution={c} onDone={onChanged} />}
          {c.permissions.canAssign && (
            <Card title="Reviewer">
              <AssignReviewer product={product} contribution={c} onAssigned={(r) => onChanged(r)} />
            </Card>
          )}
          <Card title="Review history">
            {c.reviews.length === 0 ? (
              <p className={styles.muted}>No decisions yet.</p>
            ) : (
              <ol className={styles.history}>
                {c.reviews.map((r) => (
                  <li key={r.at}>
                    <p>
                      <strong>{r.reviewer.name}</strong> {decisionLabel[r.decision].toLowerCase()}
                      <time className={styles.muted} dateTime={r.at} title={formatDateTime(r.at)}>
                        {' '}
                        · {formatRelative(r.at)}
                      </time>
                    </p>
                    {r.feedback && <p className={styles.feedback}>{r.feedback}</p>}
                  </li>
                ))}
              </ol>
            )}
            <dl className={styles.timeline}>
              <dt>Created</dt>
              <dd>{formatDateTime(c.createdAt)}</dd>
              {c.submittedAt && (
                <>
                  <dt>Submitted</dt>
                  <dd>{formatDateTime(c.submittedAt)}</dd>
                </>
              )}
              {c.decidedAt && (
                <>
                  <dt>{c.status === 'rejected' ? 'Rejected' : 'Approved'}</dt>
                  <dd>
                    {formatDateTime(c.decidedAt)} by {c.decidedBy?.name}
                  </dd>
                </>
              )}
              {c.mergedAt && (
                <>
                  <dt>Merged</dt>
                  <dd>
                    {formatDateTime(c.mergedAt)} by {c.mergedBy?.name}
                  </dd>
                </>
              )}
            </dl>
          </Card>
        </div>
      </div>
    </article>
  );
}

function ProposedContent({ item, contribution }: { item: ItemFields; contribution: ContributionDetail }) {
  const { product } = useShell();
  const owner = product.team.find((m) => m.person.id === item.owner.personId);
  return (
    <Card title={contribution.kind === 'update' ? 'Proposed version' : 'Proposed item'} description={contribution.summary || undefined}>
      <div className={styles.proposed}>
        <p className={styles.proposedMeta}>
          {item.category && (
            <>
              <CategoryIcon category={item.category} /> {categoryLabel[item.category]}
            </>
          )}{' '}
          · {capabilityName(product, item.capability)} · owner {owner?.person.name ?? item.owner.personId}
          {item.epistemic !== 'decided' && (
            <>
              {' '}
              <EpistemicBadge state={item.epistemic} />
            </>
          )}
        </p>
        <p className={styles.proposedSummary}>{item.summary}</p>
        <Markdown source={item.body} />
        {item.facts.length > 0 && (
          <div>
            <h3 className={styles.subTitle}>Key facts</h3>
            <ul className={styles.facts}>
              {item.facts.map((f) => (
                <li key={f.key}>
                  <code>{f.key}</code> = {f.value}
                </li>
              ))}
            </ul>
          </div>
        )}
        {item.relations.length > 0 && (
          <div>
            <h3 className={styles.subTitle}>Related items</h3>
            <ul className={styles.relations}>
              {item.relations.map((r) => (
                <li key={`${r.type}-${r.target}`}>
                  {outgoingRelationLabel[r.type]} <ItemLink id={r.target} />
                  {r.pinnedVersion ? <span className={styles.muted}> checked against v{r.pinnedVersion}</span> : null}
                </li>
              ))}
            </ul>
          </div>
        )}
        {item.references.length > 0 && (
          <div>
            <h3 className={styles.subTitle}>References</h3>
            <ul className={styles.relations}>
              {item.references.map((r) => (
                <li key={`${r.label}-${r.url}`}>
                  {r.url ? (
                    <a href={r.url} target="_blank" rel="noreferrer noopener">
                      {r.label}
                    </a>
                  ) : (
                    r.label
                  )}
                </li>
              ))}
            </ul>
          </div>
        )}
        {(item.assumptions.length > 0 || item.openQuestions.length > 0) && (
          <div>
            <h3 className={styles.subTitle}>Assumptions and open questions</h3>
            <ul className={styles.relations}>
              {item.assumptions.map((a) => (
                <li key={a}>Assumption: {a}</li>
              ))}
              {item.openQuestions.map((q) => (
                <li key={q}>Open question: {q}</li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </Card>
  );
}

function platformList(platforms: ItemFields['platforms'] = []): string {
  return platforms.length === 0 ? 'Shared' : platforms.map((p) => platformLabel[p]).join(', ');
}

function ChangesCard({ before, after, contribution }: { before: ItemFields; after: ItemFields; contribution: ContributionDetail }) {
  const fields: { label: string; before: string; after: string }[] = [
    { label: 'Title', before: before.title, after: after.title },
    { label: 'Summary', before: before.summary, after: after.summary },
    { label: 'Category', before: before.category ? categoryLabel[before.category] : '', after: after.category ? categoryLabel[after.category] : '' },
    { label: 'Capability', before: before.capability, after: after.capability },
    { label: 'Platforms', before: platformList(before.platforms), after: platformList(after.platforms) },
    { label: 'Certainty', before: before.epistemic, after: after.epistemic },
    { label: 'Lifecycle', before: lifecycleLabel[before.lifecycle], after: lifecycleLabel[after.lifecycle] },
    { label: 'Owner', before: before.owner.personId, after: after.owner.personId },
  ].filter((f) => f.before !== f.after);
  const relKey = (r: { type: string; target: string }) => `${r.type}:${r.target}`;
  const added = after.relations.filter((r) => !before.relations.some((b) => relKey(b) === relKey(r)));
  const removed = before.relations.filter((r) => !after.relations.some((a) => relKey(a) === relKey(r)));
  const bodyChanged = before.body.trim() !== after.body.trim();
  const nothing = fields.length === 0 && contribution.factChanges.length === 0 && added.length === 0 && removed.length === 0 && !bodyChanged;

  return (
    <Card title={`Changes from v${contribution.baseVersion}`} description="Field-level differences between the approved version and this revision.">
      {nothing ? (
        <p className={styles.muted}>No differences yet.</p>
      ) : (
        <div className={styles.changes}>
          {contribution.factChanges.length > 0 && (
            <table className={styles.diff}>
              <caption>Key facts</caption>
              <thead>
                <tr>
                  <th scope="col">Fact</th>
                  <th scope="col">Before</th>
                  <th scope="col">After</th>
                </tr>
              </thead>
              <tbody>
                {contribution.factChanges.map((fc) => (
                  <tr key={fc.key}>
                    <th scope="row">
                      <code>{fc.key}</code>
                    </th>
                    <td className={styles.before}>{fc.before || '—'}</td>
                    <td className={styles.after}>{fc.after || 'removed'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {fields.length > 0 && (
            <table className={styles.diff}>
              <caption>Fields</caption>
              <tbody>
                {fields.map((f) => (
                  <tr key={f.label}>
                    <th scope="row">{f.label}</th>
                    <td className={styles.before}>{f.before || '—'}</td>
                    <td className={styles.after}>{f.after || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {(added.length > 0 || removed.length > 0) && (
            <ul className={styles.relations}>
              {added.map((r) => (
                <li key={`a-${relKey(r)}`} className={styles.after}>
                  + {outgoingRelationLabel[r.type]} {r.target}
                </li>
              ))}
              {removed.map((r) => (
                <li key={`r-${relKey(r)}`} className={styles.before}>
                  − {outgoingRelationLabel[r.type]} {r.target}
                </li>
              ))}
            </ul>
          )}
          {bodyChanged && (
            <details className={styles.previous}>
              <summary>Content changed. Show the approved v{contribution.baseVersion} content</summary>
              <Markdown source={before.body} />
            </details>
          )}
        </div>
      )}
    </Card>
  );
}
