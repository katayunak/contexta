import { GitBranch } from 'lucide-react';
import { Link } from 'react-router';
import type { FeatureRef } from '../../api/types';
import { useShell } from '../layout/shellContext';
import styles from './FeatureBadge.module.css';

/** Names the feature branch something belongs to, linking to the feature's page. */
export function FeatureBadge({ feature }: { feature: FeatureRef }) {
  const { product } = useShell();
  return (
    <Link
      to={`/p/${product.id}/features/${encodeURIComponent(feature.id)}`}
      className={styles.badge}
      title="Feature branch inside Contexta. Not a Git branch."
    >
      <GitBranch size={12} strokeWidth={2.25} aria-hidden="true" />
      <span className="visually-hidden">Feature branch: </span>
      {feature.name}
    </Link>
  );
}
