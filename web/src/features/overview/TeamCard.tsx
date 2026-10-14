import { Link } from 'react-router';
import type { ContributionSummary } from '../../api/types';
import { ItemLink } from '../../components/items/ItemLink';
import { useShell } from '../../components/layout/shellContext';
import { Avatar } from '../../components/ui/Avatar';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import { EmptyState } from '../../components/ui/StateViews';
import { useActor } from '../../app/actor';
import { formatRelative } from '../../lib/format';
import styles from './TeamCard.module.css';

/** Leadership and members of the product. */
export function TeamCard() {
  const { product } = useShell();
  const others = product.team.filter((m) => !m.isProductManager && !m.isSupervisor);
  return (
    <Card title="Team" description={`${product.team.length} members`} actions={<Link to={`/p/${product.id}/team`}>Manage</Link>}>
      <ul className={styles.leads}>
        <li>
          <Avatar person={product.productManager} />
          <div>
            <p className={styles.name}>{product.productManager.name}</p>
            <p className={styles.role}>Product Manager · reviews product and business context</p>
          </div>
        </li>
        <li>
          <Avatar person={product.supervisor} />
          <div>
            <p className={styles.name}>{product.supervisor.name}</p>
            <p className={styles.role}>{product.supervisorTitle} · supervisor, reviews technical context</p>
          </div>
        </li>
      </ul>
      {others.length > 0 && (
        <ul className={styles.members}>
          {others.map((m) => (
            <li key={m.person.id} title={m.roles.map((r) => r.name).join(', ')}>
              <Avatar person={m.person} size={22} />
              <span className={styles.memberName}>{m.person.name}</span>
              <span className={styles.memberRole}>{m.roles.map((r) => r.name).join(', ')}</span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

/** Contributions waiting for review, with the acting person's own reviews first. */
export function PendingReviewsCard({ reviews }: { reviews: ContributionSummary[] }) {
  const { product } = useShell();
  const { actorId } = useActor();
  const sorted = [...reviews].sort((a, b) => Number(b.reviewer?.id === actorId) - Number(a.reviewer?.id === actorId));
  return (
    <Card title="Waiting for review" actions={<Link to={`/p/${product.id}/reviews`}>Review queue</Link>}>
      {sorted.length === 0 ? (
        <EmptyState compact title="Nothing to review" message="Submitted contributions appear here." />
      ) : (
        <ul className={styles.reviews}>
          {sorted.map((c) => (
            <li key={c.id}>
              <Link to={`/p/${product.id}/reviews/${c.id}`} className={styles.reviewLink}>
                {c.id}
              </Link>
              <ItemLink id={c.itemId} title={c.title} />
              <p className={styles.reviewMeta}>
                {c.contributor.name} ({c.contributor.roleName}) · reviewer {c.reviewer?.name}
                {c.submittedAt && <> · {formatRelative(c.submittedAt)}</>}
                {c.reviewer?.id === actorId && (
                  <>
                    {' '}
                    <Badge tone="violet">Assigned to you</Badge>
                  </>
                )}
              </p>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
