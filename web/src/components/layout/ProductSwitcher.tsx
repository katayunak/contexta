import { ChevronsUpDown } from 'lucide-react';
import { useLocation, useNavigate } from 'react-router';
import { sectionFromPath, useShell } from './shellContext';
import styles from './ProductSwitcher.module.css';

/** Switching product keeps the current section when it makes sense. */
export function ProductSwitcher() {
  const { product, summary, products } = useShell();
  const navigate = useNavigate();
  const location = useLocation();
  const section = sectionFromPath(location.pathname);
  const target = section === 'items' ? 'explorer' : section === 'generated' ? 'overview' : section;

  return (
    <div className={styles.switcher}>
      <label htmlFor="product-switcher" className={styles.label}>
        Product
      </label>
      <div className={styles.selectWrap}>
        <select
          id="product-switcher"
          className={styles.select}
          value={product.id}
          onChange={(e) => navigate(`/p/${e.target.value}/${target}`)}
        >
          {products.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
        <ChevronsUpDown className={styles.chevron} size={14} aria-hidden="true" />
      </div>
      <p className={styles.hint}>
        {summary.approvedItems} approved {summary.approvedItems === 1 ? 'item' : 'items'} · {summary.memberCount}{' '}
        {summary.memberCount === 1 ? 'member' : 'members'}
      </p>
    </div>
  );
}
