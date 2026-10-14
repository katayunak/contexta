import { Menu } from 'lucide-react';
import { IconButton } from '../ui/Button';
import { ActorSwitcher } from './ActorSwitcher';
import { Breadcrumbs } from './Breadcrumbs';
import { ContextSearch } from './ContextSearch';
import { useShell } from './shellContext';
import styles from './TopBar.module.css';

export function TopBar({ onOpenNav }: { onOpenNav: () => void }) {
  const { product } = useShell();
  return (
    <header className={styles.topbar}>
      <IconButton icon={Menu} label="Open navigation" className={styles.menuButton} onClick={onOpenNav} />
      <Breadcrumbs />
      <div className={styles.search}>
        <ContextSearch />
      </div>
      <ActorSwitcher productId={product.id} />
    </header>
  );
}
