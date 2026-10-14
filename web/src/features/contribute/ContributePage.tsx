import { PencilLine, Plus } from 'lucide-react';
import { Link } from 'react-router';
import type { ContributionStatus, ContributionSummary } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { ApprovalStatusBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatRelative } from '../../lib/format';
import { categoryLabel } from '../../lib/labels';
import styles from './ContributePage.module.css';

const groups: { title: string; statuses: ContributionStatus[]; hint: string }[] = [
  { title: 'Needs your changes', statuses: ['changes_requested'], hint: 'Your reviewer asked for changes. Update and resubmit.' },
  { title: 'Drafts', statuses: ['draft'], hint: 'Not submitted yet. Only you can edit them.' },
  { title: 'Waiting for review', statuses: ['pending_review'], hint: 'Submitted and routed to a reviewer.' },
  { title: 'Decided', statuses: ['approved', 'rejected'], hint: 'Approved contributions are part of the official context.' },
  { title: 'Archived', statuses: ['archived'], hint: 'Withdrawn contributions.' },
];

export function ContributePage() {
  const { product, membership } = useShell();
  const { actorId, actor } = useActor();
  const { data, error, loading, reload } = useApi<{ contributions: ContributionSummary[] }>(
    actorId ? `/api/products/${product.id}/contributions?contributor=${encodeURIComponent(actorId)}` : null,
  );
  const contributions = data?.contributions ?? [];

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Contribute"
        description="Add context from your own work: requirements, decisions, contracts, behaviors, scenarios and constraints. Drafts are reviewed before they become official."
        actions={
          membership && (
            <ButtonLink to={`/p/${product.id}/contribute/new`} variant="primary" icon={Plus}>
              New contribution
            </ButtonLink>
          )
        }
      />
      {!membership ? (
        <EmptyState
          icon={PencilLine}
          title={`${actor?.name ?? 'You'} is not a member of ${product.name}`}
          message={`Only members can contribute. Ask ${product.productManager.name} or ${product.supervisor.name} to add you, or switch who you act as.`}
        />
      ) : loading ? (
        <LoadingState label="Loading your contributions…" />
      ) : error ? (
        <ErrorState title="Contributions could not be loaded" message={error.message} onRetry={reload} />
      ) : contributions.length === 0 ? (
        <EmptyState
          icon={PencilLine}
          title="You have no contributions yet"
          message="Start with what you know best. Your role does not limit the category you can contribute."
          action={
            <ButtonLink to={`/p/${product.id}/contribute/new`} variant="primary" icon={Plus}>
              New contribution
            </ButtonLink>
          }
        />
      ) : (
        groups.map((g) => {
          const list = contributions.filter((c) => g.statuses.includes(c.status));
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
          <CategoryIcon category={c.category} size={13} /> {categoryLabel[c.category]} ·{' '}
          {c.kind === 'update' ? `revision of v${c.baseVersion}` : 'new item'} · as {c.contributor.roleName} · updated{' '}
          {formatRelative(c.updatedAt)}
          {c.reviewer && <> · reviewer {c.reviewer.name}</>}
        </p>
        {c.lastFeedback && (c.status === 'changes_requested' || c.status === 'rejected') && (
          <p className={styles.feedback}>“{c.lastFeedback}”</p>
        )}
      </div>
      <ApprovalStatusBadge status={c.status} />
    </li>
  );
}
