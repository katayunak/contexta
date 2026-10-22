import { CircleCheck, ClipboardPaste, FileUp, GitBranch, GitMerge, GitPullRequest, PencilLine, Plus } from 'lucide-react';
import { Link, useSearchParams } from 'react-router';
import type { ContributionStatus, ContributionSummary, FeatureSummary } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { FeatureBadge } from '../../components/items/FeatureBadge';
import { PlatformBadges, platformIcon } from '../../components/items/Platforms';
import { ContributionStatusBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatRelative } from '../../lib/format';
import { categoryLabel, defaultSection, platformSections, plural } from '../../lib/labels';
import { awaitingYourMerge } from '../../lib/review';
import { featureProgress } from '../branches/featureText';
import { DraftsAwaitingApproval } from '../generated/DraftsAwaitingApproval';
import styles from './ContributePage.module.css';

/** Route: /p/:productId/contribute. Everyone's own work: adding context and following it to main. */
export function ContributePage() {
  const { product, membership, isProductManager, isSupervisor, summary } = useShell();
  const toMerge = awaitingYourMerge(summary, { isProductManager, isSupervisor });
  const { actorId, actor } = useActor();
  const [params] = useSearchParams();
  const { data, error, loading, reload } = useApi<{ contributions: ContributionSummary[] }>(
    membership ? `/api/products/${product.id}/contributions` : null,
    actorId,
  );
  const all = data?.contributions ?? [];
  const mine = all.filter((c) => c.contributor.id === actorId);
  const toReview = all.filter((c) => c.status === 'pending_review' && c.reviewer?.id === actorId);
  const imported = Number(params.get('imported') ?? 0);

  const groups: { title: string; statuses: ContributionStatus[]; hint: string }[] = [
    {
      title: 'Needs your changes',
      statuses: ['changes_requested'],
      hint: 'Your reviewer asked for changes, or the supervisor sent it back before merging. Update and resubmit.',
    },
    { title: 'Drafts', statuses: ['draft'], hint: 'Not submitted yet. Only you can edit them.' },
    { title: 'Waiting for review', statuses: ['pending_review'], hint: 'Submitted and routed to a reviewer.' },
    {
      title: 'Approved, awaiting merge',
      statuses: ['awaiting_merge'],
      hint: `Approved by the reviewer. Their group's supervisor merges them into main (the Product Manager for product context, the ${product.supervisorTitle} for the rest), with their feature branch if they have one; until then they are not official context.`,
    },
    { title: 'Merged or rejected', statuses: ['approved', 'rejected'], hint: 'Merged contributions are part of the official context.' },
    { title: 'Archived', statuses: ['archived'], hint: 'Withdrawn contributions.' },
  ];

  if (!membership) {
    return (
      <div className={styles.page}>
        <PageHeader eyebrow={product.name} title="My work" />
        <EmptyState
          icon={PencilLine}
          title={`${actor?.name ?? 'You'} is not a member of ${product.name}`}
          message={`Only members can contribute. Ask ${product.productManager.name} or ${product.supervisor.name} to add you, or switch who you act as.`}
        />
      </div>
    );
  }

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="My work"
        description="Add context from your own work: requirements, decisions, contracts, behaviors, scenarios and constraints. Each contribution is reviewed, then merged into main by the supervisor before it becomes official."
        actions={
          <>
            <ButtonLink to={`/p/${product.id}/contribute/new`} icon={Plus}>
              Write manually
            </ButtonLink>
            <ButtonLink
              to={`/p/${product.id}/contribute/import?platform=${defaultSection(membership.roles.map((r) => r.id))}`}
              variant="primary"
              icon={FileUp}
            >
              Upload or paste context
            </ButtonLink>
          </>
        }
      />
      {imported > 0 && (
        <p className={styles.notice} role="status">
          <CircleCheck size={16} aria-hidden="true" />
          {params.get('submitted')
            ? `Imported ${plural(imported, 'draft', 'drafts')} and submitted them for review.`
            : `Imported ${plural(imported, 'draft', 'drafts')}. Check them, then submit each for review.`}
        </p>
      )}

      {(toReview.length > 0 || toMerge > 0) && (
        <Card title="Assigned to you" description="Work that is waiting for you.">
          <ul className={styles.list}>
            {toMerge > 0 && (
              <li className={styles.row}>
                <div className={styles.main}>
                  <Link to={`/p/${product.id}/supervisor`} className={styles.title}>
                    <GitMerge size={15} aria-hidden="true" className={styles.titleIcon} />
                    {plural(toMerge, 'approved contribution is', 'approved contributions are')} waiting for you to merge
                  </Link>
                  <p className={styles.meta}>Open the Supervisor panel to merge them into main or send them back.</p>
                </div>
              </li>
            )}
            {toReview.map((c) => (
              <li key={c.id} className={styles.row}>
                <div className={styles.main}>
                  <Link to={`/p/${product.id}/reviews/${c.id}`} className={styles.title}>
                    <span className={styles.ids}>
                      {c.id} · {c.itemId}
                    </span>
                    {c.title || 'Untitled'}
                  </Link>
                  <p className={styles.meta}>
                    <GitPullRequest size={13} aria-hidden="true" /> Review requested · {c.contributor.name} ({c.contributor.roleName})
                    {c.submittedAt && <> · submitted {formatRelative(c.submittedAt)}</>}
                  </p>
                </div>
                <ContributionStatusBadge status={c.status} />
              </li>
            ))}
          </ul>
        </Card>
      )}

      <DraftsAwaitingApproval />

      <MyFeatures />

      <Card
        title="Add context"
        description={
          <>
            Upload or paste files you already have. Each file becomes a draft in the section you choose. Not sure what to write? The{' '}
            <Link to={`/p/${product.id}/guide`}>Context guide</Link> lists the questions for your role and instructions for your own coding
            agent.
          </>
        }
      >
        <ul className={styles.sections}>
          {platformSections.map((s) => {
            const Icon = platformIcon[s.id];
            const to = `/p/${product.id}/contribute/import?platform=${s.id}`;
            return (
              <li key={s.id} className={styles.sectionCard}>
                <Icon size={18} aria-hidden="true" />
                <span className={styles.sectionName}>{s.label}</span>
                <span className={styles.sectionText}>{s.description}</span>
                <span className={styles.sectionLinks}>
                  <Link to={to} aria-label={`Upload ${s.label} context`}>
                    <FileUp size={13} aria-hidden="true" /> Upload
                  </Link>
                  <Link to={`${to}&mode=paste`} aria-label={`Paste ${s.label} context`}>
                    <ClipboardPaste size={13} aria-hidden="true" /> Paste
                  </Link>
                </span>
              </li>
            );
          })}
          <li className={styles.sectionCard}>
            <PencilLine size={18} aria-hidden="true" />
            <span className={styles.sectionName}>Write manually</span>
            <span className={styles.sectionText}>Use the editor for references, facts, relationships and open questions.</span>
            <span className={styles.sectionLinks}>
              <Link to={`/p/${product.id}/contribute/new`}>
                <Plus size={13} aria-hidden="true" /> Open the editor
              </Link>
            </span>
          </li>
        </ul>
      </Card>

      {loading ? (
        <LoadingState label="Loading your contributions…" />
      ) : error ? (
        <ErrorState title="Contributions could not be loaded" message={error.message} onRetry={reload} />
      ) : mine.length === 0 ? (
        <EmptyState
          icon={PencilLine}
          title="You have no contributions yet"
          message="Start with what you know best: upload or paste a file in one of the sections above, or write a contribution by hand. Your role does not limit the category you can contribute."
        />
      ) : (
        groups.map((g) => {
          const list = mine.filter((c) => g.statuses.includes(c.status));
          if (list.length === 0) return null;
          return (
            <Card key={g.title} title={`${g.title} (${list.length})`} description={g.hint}>
              <ul className={styles.list}>
                {list.map((c) => (
                  <ContributionRow key={c.id} contribution={c} productId={product.id} />
                ))}
              </ul>
            </Card>
          );
        })
      )}
    </div>
  );
}

function ContributionRow({ contribution: c, productId }: { contribution: ContributionSummary; productId: string }) {
  const editable = c.status === 'draft' || c.status === 'changes_requested';
  const to = editable ? `/p/${productId}/contribute/${c.id}` : `/p/${productId}/reviews/${c.id}`;
  return (
    <li className={styles.row}>
      <div className={styles.main}>
        <Link to={to} className={styles.title}>
          <span className={styles.ids}>
            {c.id} · {c.itemId}
          </span>
          {c.title || 'Untitled'}
        </Link>
        <p className={styles.meta}>
          <PlatformBadges platforms={c.platforms} /> <CategoryIcon category={c.category} size={13} /> {categoryLabel[c.category]} ·{' '}
          {c.kind === 'update' ? (c.baseVersion > 0 ? `revision of v${c.baseVersion}` : 'revision') : 'new item'} · as {c.contributor.roleName} ·
          updated{' '}
          {formatRelative(c.updatedAt)}
          {c.reviewer && <> · reviewer {c.reviewer.name}</>}
          {c.mergedBy && <> · merged by {c.mergedBy.name}</>}
          {c.feature && (
            <>
              {' '}
              <FeatureBadge feature={c.feature} />
            </>
          )}
        </p>
        {c.lastFeedback && (c.status === 'changes_requested' || c.status === 'rejected') && (
          <p className={styles.feedback}>“{c.lastFeedback}”</p>
        )}
        {c.mergeConflict && <p className={styles.feedback}>Conflicts with main: {c.mergeConflict}</p>}
      </div>
      <ContributionStatusBadge status={c.status} />
    </li>
  );
}

/** Open feature branches the acting person started or contributes to. */
function MyFeatures() {
  const { product } = useShell();
  const { actorId } = useActor();
  const { data } = useApi<{ features: FeatureSummary[] }>(`/api/products/${product.id}/features`, actorId);
  if (!data) return null;
  const mine = data.features.filter(
    (f) => f.status === 'open' && (f.createdBy.id === actorId || f.contributors.some((c) => c.id === actorId)),
  );
  return (
    <Card
      title="My feature branches"
      description="Open feature branches you started or contribute to."
      actions={<Link to={`/p/${product.id}/features`}>All feature branches</Link>}
    >
      {mine.length === 0 ? (
        <p className={styles.meta}>
          You are not working on a feature branch. <Link to={`/p/${product.id}/features`}>Start or join one</Link> when a feature needs
          context that is not in main yet.
        </p>
      ) : (
        <ul className={styles.list}>
          {mine.map((f) => (
            <li key={f.id} className={styles.row}>
              <div className={styles.main}>
                <Link to={`/p/${product.id}/features/${f.id}`} className={styles.title}>
                  <GitBranch size={15} aria-hidden="true" className={styles.titleIcon} />
                  {f.name}
                </Link>
                <p className={styles.meta}>
                  {featureProgress(f)}
                  {f.conflicts > 0 && <> · {plural(f.conflicts, 'conflict', 'conflicts')} with main</>}
                </p>
              </div>
              <Link
                to={`/p/${product.id}/contribute/import?platform=shared&feature=${encodeURIComponent(f.id)}`}
                aria-label={`Add context to ${f.name}`}
              >
                Add context
              </Link>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
