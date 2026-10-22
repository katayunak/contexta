import {
  Activity,
  ArrowLeft,
  BookOpen,
  Bot,
  Database,
  FolderTree,
  GitBranch,
  GitMerge,
  GitPullRequest,
  LayoutDashboard,
  PencilLine,
  Users,
  Waypoints,
  X,
  type LucideIcon,
} from 'lucide-react';
import { Link, NavLink, useLocation } from 'react-router';
import type { Meta } from '../../api/types';
import { awaitingYourMerge } from '../../lib/review';
import { IconButton } from '../ui/Button';
import { Logo } from './Logo';
import { ProductSwitcher } from './ProductSwitcher';
import { useShell } from './shellContext';
import styles from './Sidebar.module.css';

interface NavEntry {
  section: string;
  label: string;
  icon: LucideIcon;
  /** Only the Product Manager and the Engineering Manager, who each merge their own group, see this entry. */
  leadsOnly?: boolean;
}

const entries: NavEntry[] = [
  { section: 'overview', label: 'Overview', icon: LayoutDashboard },
  { section: 'team', label: 'Team & Roles', icon: Users },
  { section: 'explorer', label: 'Context Explorer', icon: FolderTree },
  { section: 'contribute', label: 'My work', icon: PencilLine },
  { section: 'guide', label: 'Context guide', icon: BookOpen },
  { section: 'instructions', label: 'Role instructions', icon: Bot },
  { section: 'features', label: 'Feature branches', icon: GitBranch },
  { section: 'reviews', label: 'Review Queue', icon: GitPullRequest },
  { section: 'supervisor', label: 'Supervisor panel', icon: GitMerge, leadsOnly: true },
  { section: 'impact', label: 'Changes & Impact', icon: Waypoints },
  { section: 'activity', label: 'Activity', icon: Activity },
];

interface SidebarProps {
  open: boolean;
  onClose: () => void;
}

export function Sidebar({ open, onClose }: SidebarProps) {
  const { product, summary, meta, isLead, isProductManager, isSupervisor } = useShell();
  // Each supervisor's own group: the other group's contributions aren't theirs to merge.
  const toMerge = awaitingYourMerge(summary, { isProductManager, isSupervisor });
  const location = useLocation();
  // Item pages and the context graph belong to the Explorer.
  const inExplorer =
    location.pathname.startsWith(`/p/${product.id}/items/`) || location.pathname === `/p/${product.id}/graph`;
  const visible = entries.filter((e) => !e.leadsOnly || isLead);

  return (
    <aside className={styles.sidebar} data-open={open} aria-label="Sidebar">
      <div className={styles.top}>
        <Link to="/products" className={styles.brand}>
          <Logo />
          <span>Contexta</span>
        </Link>
        <IconButton icon={X} label="Close navigation" className={styles.close} onClick={onClose} />
      </div>

      <div className={styles.productBlock}>
        <Link to="/products" className={styles.allProducts}>
          <ArrowLeft size={13} aria-hidden="true" />
          All products
        </Link>
        <ProductSwitcher />
      </div>

      <nav aria-label={`${product.name} sections`}>
        <ul className={styles.nav}>
          {visible.map(({ section, label, icon: Icon }) => (
            <li key={section}>
              <NavLink
                to={`/p/${product.id}/${section}`}
                className={({ isActive }) =>
                  isActive || (section === 'explorer' && inExplorer)
                    ? `${styles.item} ${styles.active}`
                    : styles.item
                }
              >
                <Icon size={16} aria-hidden="true" />
                <span>{label}</span>
                {section === 'reviews' && summary.pendingReviews > 0 && (
                  <span className={styles.count} aria-label={`${summary.pendingReviews} pending`}>
                    {summary.pendingReviews}
                  </span>
                )}
                {section === 'features' && summary.openFeatures > 0 && (
                  <span className={styles.count} aria-label={`${summary.openFeatures} open`}>
                    {summary.openFeatures}
                  </span>
                )}
                {section === 'supervisor' && toMerge > 0 && (
                  <span className={styles.count} aria-label={`${toMerge} awaiting your merge`}>
                    {toMerge}
                  </span>
                )}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>

      {meta && <StorageNotice meta={meta} />}
    </aside>
  );
}

/** Makes it explicit where the data on screen is stored. */
function StorageNotice({ meta }: { meta: Meta }) {
  const synced = meta.storage.mode === 'github' && meta.storage.githubConfigured;
  return (
    <div className={styles.storage} data-synced={synced} title={meta.storage.description}>
      <p className={styles.storageTitle}>
        <Database size={14} aria-hidden="true" />
        {meta.storage.label}
      </p>
      <p className={styles.storageText}>
        {synced ? 'Synchronized with GitHub' : 'Not synchronized with GitHub'}
        <span className="visually-hidden">. {meta.storage.description}</span>
      </p>
    </div>
  );
}
