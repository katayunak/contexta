import { Link, Outlet } from 'react-router';
import { ActorSwitcher } from './ActorSwitcher';
import { Logo } from './Logo';
import styles from './GlobalShell.module.css';

/** Layout for pages outside a single product, such as the product catalog. */
export function GlobalShell() {
  return (
    <div className={styles.shell}>
      <a href="#main" className={styles.skipLink}>
        Skip to content
      </a>
      <header className={styles.header}>
        <Link to="/products" className={styles.brand}>
          <Logo />
          <span>Contexta</span>
        </Link>
        <ActorSwitcher />
      </header>
      <main id="main" className={styles.content} tabIndex={-1}>
        <Outlet />
      </main>
    </div>
  );
}
