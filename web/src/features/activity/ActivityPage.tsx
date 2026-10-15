import { Activity } from 'lucide-react';
import { useSearchParams } from 'react-router';
import type { ActivityEvent } from '../../api/types';
import { useApi } from '../../api/useApi';
import { ActivityList } from '../../components/activity/ActivityList';
import { useShell } from '../../components/layout/shellContext';
import { Card } from '../../components/ui/Card';
import { Select } from '../../components/ui/Field';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import styles from './ActivityPage.module.css';

const groups = [
  { id: '', label: 'All activity' },
  { id: 'contributions', label: 'Contributions' },
  { id: 'reviews', label: 'Reviews and merges' },
  { id: 'features', label: 'Feature branches' },
  { id: 'context', label: 'Context and main-context generation' },
  { id: 'team', label: 'Product and team' },
];

export function ActivityPage() {
  const { product } = useShell();
  const [params, setParams] = useSearchParams();
  const group = params.get('group') ?? '';
  const actor = params.get('actor') ?? '';
  const query = new URLSearchParams({ limit: '200' });
  if (group) query.set('group', group);
  if (actor) query.set('actor', actor);
  const { data, error, loading, reload } = useApi<{ events: ActivityEvent[] }>(`/api/products/${product.id}/activity?${query}`);

  const set = (key: string, value: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (value) next.set(key, value);
        else next.delete(key);
        return next;
      },
      { replace: true },
    );

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Activity"
        description="Contributions, reviews, approvals, team changes and main-context generations, newest first."
      />
      <div className={styles.filters}>
        <label className={styles.filter}>
          <span>Show</span>
          <Select value={group} onChange={(e) => set('group', e.target.value)}>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.label}
              </option>
            ))}
          </Select>
        </label>
        <label className={styles.filter}>
          <span>Person</span>
          <Select value={actor} onChange={(e) => set('actor', e.target.value)}>
            <option value="">Everyone</option>
            <option value="contexta">Contexta (system)</option>
            {product.team.map((m) => (
              <option key={m.person.id} value={m.person.id}>
                {m.person.name}
              </option>
            ))}
          </Select>
        </label>
      </div>
      <Card title="Events">
        {loading ? (
          <LoadingState label="Loading activity…" />
        ) : error ? (
          <ErrorState title="Activity could not be loaded" message={error.message} onRetry={reload} />
        ) : !data || data.events.length === 0 ? (
          <EmptyState compact icon={Activity} title="No matching activity" message="Change the filters to see more." />
        ) : (
          <ActivityList events={data.events} />
        )}
      </Card>
    </div>
  );
}
