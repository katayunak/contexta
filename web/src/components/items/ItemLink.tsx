import { Link } from 'react-router';
import { useShell } from '../layout/shellContext';
import styles from './ItemLink.module.css';

/** Links to an item's detail page within the current product. */
export function ItemLink({ id, title }: { id: string; title?: string }) {
  const { product } = useShell();
  return (
    <Link to={`/p/${product.id}/items/${encodeURIComponent(id)}`} className={styles.link}>
      <span className={styles.id}>{id}</span>
      {title && <span className={styles.title}>{title}</span>}
    </Link>
  );
}
