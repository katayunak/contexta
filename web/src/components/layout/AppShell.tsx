import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link, Outlet, useLocation, useParams } from 'react-router';
import type { Meta, ProductDetail, ProductSummary } from '../../api/types';
import { useApi } from '../../api/useApi';
import { useActor } from '../../app/actor';
import { EmptyState, ErrorState, LoadingState } from '../ui/StateViews';
import { Sidebar } from './Sidebar';
import { TopBar } from './TopBar';
import { ShellContext, type ShellValue } from './shellContext';
import styles from './AppShell.module.css';

/** Layout for everything inside one product: /p/:productId/… */
export function AppShell() {
  const { productId = '' } = useParams();
  const location = useLocation();
  const { actorId } = useActor();
  const products = useApi<{ products: ProductSummary[] }>('/api/products');
  const detail = useApi<ProductDetail>(`/api/products/${encodeURIComponent(productId)}`);
  const meta = useApi<Meta>('/api/meta');
  const [navOpen, setNavOpen] = useState(false);

  // Close the mobile navigation whenever the route changes.
  useEffect(() => setNavOpen(false), [location.pathname, location.search]);

  useEffect(() => {
    if (!navOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setNavOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [navOpen]);

  const refreshProducts = products.refresh;
  const refreshDetail = detail.refresh;
  const refreshProduct = useCallback(() => {
    refreshProducts();
    refreshDetail();
  }, [refreshProducts, refreshDetail]);

  const list = products.data?.products;
  const summary = list?.find((p) => p.id === productId);
  const product = detail.data;
  const value = useMemo<ShellValue | null>(() => {
    if (!product || !summary || !list) return null;
    const membership = product.team.find((m) => m.person.id === actorId);
    const isProductManager = product.productManager.id === actorId;
    const isSupervisor = product.supervisor.id === actorId;
    return {
      product,
      summary,
      products: list,
      meta: meta.data,
      membership,
      isProductManager,
      isSupervisor,
      isLead: isProductManager || isSupervisor,
      refreshProduct,
    };
  }, [product, summary, list, meta.data, actorId, refreshProduct]);

  if (products.loading || detail.loading) {
    return <LoadingState label="Loading product…" />;
  }
  if (detail.error?.status === 404 || (list && !summary)) {
    return (
      <EmptyState
        title="Product not found"
        message={`There is no product with the ID “${productId}”.`}
        action={<Link to="/products">Back to all products</Link>}
      />
    );
  }
  const error = products.error ?? detail.error;
  if (error || !value) {
    return (
      <ErrorState
        title="Contexta can't load this product"
        message={error?.message ?? 'Unknown error.'}
        onRetry={() => {
          products.reload();
          detail.reload();
        }}
      />
    );
  }

  return (
    <ShellContext.Provider value={value}>
      <a href="#main" className={styles.skipLink}>
        Skip to content
      </a>
      <div className={styles.shell}>
        <Sidebar open={navOpen} onClose={() => setNavOpen(false)} />
        {navOpen && <div className={styles.backdrop} onClick={() => setNavOpen(false)} aria-hidden="true" />}
        <div className={styles.main}>
          <TopBar onOpenNav={() => setNavOpen(true)} />
          <main id="main" className={styles.content} tabIndex={-1}>
            <Outlet />
          </main>
        </div>
      </div>
    </ShellContext.Provider>
  );
}
