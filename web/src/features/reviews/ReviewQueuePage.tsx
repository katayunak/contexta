import { GitPullRequest } from 'lucide-react';
import { Link, useSearchParams } from 'react-router';
import type { ContributionSummary } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { CategoryIcon } from '../../components/items/CategoryIcon';
import { FeatureBadge } from '../../components/items/FeatureBadge';
import { ContributionStatusBadge } from '../../components/items/StatusBadges';
import { useShell } from '../../components/layout/shellContext';
import { Avatar } from '../../components/ui/Avatar';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { formatRelative } from '../../lib/format';
import { categoryLabel, plural } from '../../lib/labels';
import styles from './ReviewQueuePage.module.css';

type View = 'mine' | 'pending' | 'relationships' | 'merge' | 'changes' | 'decided' | 'all';

const views: { id: View; label: string; matches: (c: ContributionSummary, actorId: string | null) => boolean }[] = [
  { id: 'mine', label: 'Assigned to me', matches: (c, a) => c.status === 'pending_review' && c.reviewer?.id === a },
  { id: 'pending', label: 'All pending', matches: (c) => c.status === 'pending_review' },
  {
    id: 'relationships',
    label: 'Relationships to approve',
    matches: (c) => c.undecidedRelations > 0 && (c.status === 'pending_review' || c.status === 'awaiting_merge'),
  },
  { id: 'merge', label: 'Approved, awaiting merge', matches: (c) => c.status === 'awaiting_merge' && !c.feature },
  { id: 'changes', label: 'Changes requested', matches: (c) => c.status === 'changes_requested' },
  { id: 'decided', label: 'Merged or rejected', matches: (c) => c.status === 'approved' || c.status === 'rejected' },
  { id: 'all', label: 'All', matches: () => true },
];

export function ReviewQueuePage() {
  const { product } = useShell();
  const { actorId } = useActor();
  const [params, setParams] = useSearchParams();
  const view = (views.find((v) => v.id === params.get('view'))?.id ?? 'mine') as View;
  const { data, error, loading, reload } = useApi<{ contributions: ContributionSummary[] }>(
    `/api/products/${product.id}/contributions`,
  );
  const all = (data?.contributions ?? []).filter((c) => c.status !== 'draft');
  const current = views.find((v) => v.id === view)!;
  const list = all.filter((c) => current.matches(c, actorId));

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Review Queue"
        description={`Product and business context is reviewed by the Product Manager (${product.productManager.name}); technical context by the ${product.supervisorTitle} (${product.supervisor.name}); other context by an assigned reviewer. Either of them approves the relationships Contexta finds. Approved contributions reach main when their group's supervisor merges them: the Product Manager for product context, the ${product.supervisorTitle} for the rest.`}
      />
      <div className={styles.tabs} role="tablist" aria-label="Review views">
        {views.map((v) => {
          const count = all.filter((c) => v.matches(c, actorId)).length;
          return (
            <button
              key={v.id}
              type="button"
              role="tab"
              aria-selected={view === v.id}
              onClick={() => setParams(v.id === 'mine' ? {} : { view: v.id }, { replace: true })}
            >
              {v.label}
              <span className={styles.count}>{count}</span>
            </button>
          );
        })}
      </div>

      {loading ? (
        <LoadingState label="Loading the review queue…" />
      ) : error ? (
        <ErrorState title="The review queue could not be loaded" message={error.message} onRetry={reload} />
      ) : list.length === 0 ? (
        <EmptyState
          icon={GitPullRequest}
          title={
            view === 'mine'
              ? 'Nothing is waiting for your review'
              : view === 'relationships'
                ? 'No relationships are waiting for a decision'
                : 'No contributions here'
          }
          message={
            view === 'mine'
              ? 'Contributions routed to you appear here.'
              : view === 'relationships'
                ? 'Relationships Contexta finds in submitted context appear here for the Product Manager and the supervisor.'
                : 'Try another view.'
          }
        />
      ) : (
        <div className={styles.tableWrap} role="tabpanel">
          <table className={styles.table}>
            <thead>
              <tr>
                <th scope="col">Contribution</th>
                <th scope="col">Contributor</th>
                <th scope="col">Reviewer</th>
                <th scope="col">Status</th>
                <th scope="col">Submitted</th>
              </tr>
            </thead>
            <tbody>
              {list.map((c) => (
                <tr key={c.id}>
                  <td>
                    <Link to={`/p/${product.id}/reviews/${c.id}`} className={styles.title}>
                      <span className={styles.ids}>
                        {c.id} · {c.itemId}
                      </span>
                      {c.title}
                    </Link>
                    <p className={styles.meta}>
                      <CategoryIcon category={c.category} size={13} /> {categoryLabel[c.category]} ·{' '}
                      {c.kind === 'update' ? `revision of v${c.baseVersion}` : 'new item'}
                      {c.undecidedRelations > 0 && <> · {plural(c.undecidedRelations, 'relationship', 'relationships')} to approve</>}
                      {c.feature && (
                        <>
                          {' '}
                          <FeatureBadge feature={c.feature} />
                        </>
                      )}
                    </p>
                  </td>
                  <td>
                    <span className={styles.person}>
                      <Avatar person={c.contributor} size={22} />
                      <span>
                        {c.contributor.name}
                        <span className={styles.role}>{c.contributor.roleName}</span>
                      </span>
                    </span>
                  </td>
                  <td>
                    {c.reviewer ? (
                      <span className={styles.person}>
                        <Avatar person={c.reviewer} size={22} />
                        <span>
                          {c.reviewer.name}
                          <span className={styles.role}>{c.reviewerReason}</span>
                        </span>
                      </span>
                    ) : (
                      <span className={styles.role}>Not routed yet</span>
                    )}
                  </td>
                  <td>
                    <ContributionStatusBadge status={c.status} />
                  </td>
                  <td className={styles.when}>{c.submittedAt ? formatRelative(c.submittedAt) : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
