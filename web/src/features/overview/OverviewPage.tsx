import { FileUp, PencilLine } from 'lucide-react';
import { Link } from 'react-router';
import type { Overview } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { ActivityList } from '../../components/activity/ActivityList';
import { useShell } from '../../components/layout/shellContext';
import { ButtonLink } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import { defaultSection } from '../../lib/labels';
import { BriefCard } from './BriefCard';
import { MainContextPanel } from './MainContextPanel';
import { OverviewHeader, StatTiles } from './OverviewHeader';
import { PendingReviewsCard, TeamCard } from './TeamCard';
import styles from './OverviewPage.module.css';

export function OverviewPage() {
  const { product, membership, refreshProduct } = useShell();
  const { actorId } = useActor();
  // The main context says what the acting person may do with its AI-written document.
  const { data, error, loading, reload, refresh } = useApi<Overview>(`/api/products/${product.id}/overview`, actorId);

  if (loading) return <LoadingState label="Generating the product overview…" />;
  if (error) return <ErrorState title="The overview could not be loaded" message={error.message} onRetry={reload} />;
  if (!data) return null;

  return (
    <div className={styles.page}>
      <OverviewHeader overview={data} />
      <StatTiles overview={data} />
      {membership &&
        data.counts.approved + data.counts.drafts + data.counts.pendingReview + data.counts.changesRequested + data.counts.awaitingMerge === 0 && (
        <EmptyState
          icon={FileUp}
          title={`${product.name} has no context yet`}
          message="Start with what the team already has: upload or paste specs, decisions and notes. Each file becomes a draft for review."
          action={
            <span className={styles.startActions}>
              <ButtonLink
                to={`/p/${product.id}/contribute/import?platform=${defaultSection(membership.roles.map((r) => r.id))}`}
                variant="primary"
                icon={FileUp}
              >
                Upload or paste context
              </ButtonLink>
              <ButtonLink to={`/p/${product.id}/contribute/new`} icon={PencilLine}>
                Write manually
              </ButtonLink>
            </span>
          }
        />
      )}
      <div className={styles.columns}>
        <MainContextPanel mainContext={data.mainContext} onChanged={refresh} />
        <div className={styles.aside}>
          <BriefCard
            onSaved={() => {
              refreshProduct();
              refresh();
            }}
          />
          <TeamCard />
          <PendingReviewsCard reviews={data.pendingReviews} />
          {data.issues.length > 0 && (
            <Card title="Content issues" description="Consistency problems in approved content.">
              <ul className={styles.issues}>
                {data.issues.map((is) => (
                  <li key={`${is.itemId}-${is.message}`}>
                    <strong>{is.itemId}</strong> {is.message}
                  </li>
                ))}
              </ul>
            </Card>
          )}
          <Card title="Recent activity" actions={<Link to={`/p/${product.id}/activity`}>All activity</Link>}>
            {data.recentActivity.length === 0 ? (
              <EmptyState compact title="No activity yet" message="Contributions and reviews appear here." />
            ) : (
              <ActivityList events={data.recentActivity} compact />
            )}
          </Card>
        </div>
      </div>
    </div>
  );
}
