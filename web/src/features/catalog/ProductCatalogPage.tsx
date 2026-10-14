import { Boxes, CircleCheck, GitPullRequestDraft, Plus, TriangleAlert, Users } from 'lucide-react';
import { Link } from 'react-router';
import type { HealthLevel, ProductSummary } from '../../api/types';
import { useApi } from '../../api/useApi';
import { Avatar } from '../../components/ui/Avatar';
import { Badge, type Tone } from '../../components/ui/Badge';
import { ButtonLink } from '../../components/ui/Button';
import { PageHeader } from '../../components/ui/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/ui/StateViews';
import styles from './ProductCatalogPage.module.css';

const healthTone: Record<HealthLevel, Tone> = { attention: 'warn', review: 'violet', healthy: 'ok' };
const healthIcon = { attention: TriangleAlert, review: GitPullRequestDraft, healthy: CircleCheck };

export function ProductCatalogPage() {
  const { data, error, loading, reload } = useApi<{ products: ProductSummary[] }>('/api/products');
  const products = data?.products ?? [];

  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow="Products"
        title="Product catalog"
        description="Each product has its own team, roles, context items, reviews and generated main context."
        actions={
          <ButtonLink to="/products/new" variant="primary" icon={Plus}>
            New product
          </ButtonLink>
        }
      />
      {loading ? (
        <LoadingState label="Loading products…" />
      ) : error ? (
        <ErrorState title="Products could not be loaded" message={error.message} onRetry={reload} />
      ) : products.length === 0 ? (
        <EmptyState
          icon={Boxes}
          title="No products yet"
          message="Create the first product to start collecting its context."
          action={
            <ButtonLink to="/products/new" variant="primary" icon={Plus}>
              New product
            </ButtonLink>
          }
        />
      ) : (
        <ul className={styles.grid} aria-label="Products">
          {products.map((p) => (
            <ProductCard key={p.id} product={p} />
          ))}
        </ul>
      )}
    </div>
  );
}

function ProductCard({ product: p }: { product: ProductSummary }) {
  const HealthIcon = healthIcon[p.health.level];
  return (
    <li>
      <Link to={`/p/${p.id}/overview`} className={styles.card}>
        <div className={styles.cardHead}>
          <h2 className={styles.name}>{p.name}</h2>
          <Badge tone={healthTone[p.health.level]} icon={HealthIcon} title={p.health.reasons.join('; ')}>
            {p.health.headline}
          </Badge>
        </div>
        <p className={styles.description}>{p.description}</p>
        <dl className={styles.leads}>
          <div>
            <dt>Product Manager</dt>
            <dd>
              <Avatar person={p.productManager} size={22} />
              <span>{p.productManager.name}</span>
            </dd>
          </div>
          <div>
            <dt>{p.supervisor.roleName}</dt>
            <dd>
              <Avatar person={p.supervisor} size={22} />
              <span>{p.supervisor.name}</span>
            </dd>
          </div>
        </dl>
        <ul className={styles.stats}>
          <li>
            <strong>{p.approvedItems}</strong> approved items
          </li>
          <li>
            <strong>{p.pendingReviews}</strong> pending reviews
          </li>
          <li>
            <Users size={13} aria-hidden="true" /> {p.memberCount} members
          </li>
          <li>{p.capabilityCount} capabilities</li>
        </ul>
      </Link>
    </li>
  );
}
