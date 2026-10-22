import { ChevronRight } from 'lucide-react';
import { Link, useLocation } from 'react-router';
import { sectionLabel, useShell } from './shellContext';
import styles from './Breadcrumbs.module.css';

interface Crumb {
  label: string;
  to?: string;
  mono?: boolean;
}

export function Breadcrumbs() {
  const { product } = useShell();
  const location = useLocation();
  const [, , , section = 'overview', sub] = location.pathname.split('/');
  const base = `/p/${product.id}`;

  const crumbs: Crumb[] = [{ label: product.name, to: `${base}/overview` }];
  // Items live in the explorer; AI drafts belong to the main context on the Overview.
  const sectionPath = section === 'items' ? 'explorer' : section === 'generated' ? 'overview' : section;
  crumbs.push({ label: sectionLabel[section] ?? 'Not found', to: `${base}/${sectionPath}` });
  const named: Record<string, string> = { new: 'New contribution', import: 'Add context' };
  const role = section === 'instructions' && sub ? product.roles.find((r) => r.id === decodeURIComponent(sub)) : undefined;
  if (role) crumbs.push({ label: role.name });
  else if (sub) crumbs.push({ label: named[sub] ?? decodeURIComponent(sub), mono: !named[sub] });

  return (
    <nav aria-label="Breadcrumb" className={styles.breadcrumbs}>
      <ol>
        {crumbs.map((crumb, i) => {
          const last = i === crumbs.length - 1;
          return (
            <li key={`${i}-${crumb.label}`} className={i === 0 ? styles.root : undefined}>
              {i > 0 && <ChevronRight className={styles.separator} size={14} aria-hidden="true" />}
              {last || !crumb.to ? (
                <span className={styles.current} data-mono={crumb.mono || undefined} aria-current={last ? 'page' : undefined}>
                  {crumb.label}
                </span>
              ) : (
                <Link to={crumb.to}>{crumb.label}</Link>
              )}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
