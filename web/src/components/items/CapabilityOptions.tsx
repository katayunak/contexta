import { Link } from 'react-router';
import type { ProductDetail } from '../../api/types';
import { useShell } from '../layout/shellContext';

/** Shown for context that applies to the whole product rather than one capability. */
export const WHOLE_PRODUCT = 'Whole product';

/** The capability's name, or "Whole product" for items without one. */
export function capabilityName(product: ProductDetail, id: string): string {
  if (!id) return WHOLE_PRODUCT;
  return product.capabilities.find((c) => c.id === id)?.name ?? id;
}

/** Capability options for a <Select>. The empty value means the whole product. */
export function CapabilityOptions({ product }: { product: ProductDetail }) {
  return (
    <>
      <option value="">{WHOLE_PRODUCT} (no capability)</option>
      {product.capabilities.map((c) => (
        <option key={c.id} value={c.id}>
          {c.name}
        </option>
      ))}
    </>
  );
}

/** Explains what a capability is for, and where capabilities are defined. */
export function CapabilityHint() {
  const { product, isLead } = useShell();
  if (product.capabilities.length === 0) {
    return isLead ? (
      <>
        {product.name} has no capabilities yet. <Link to={`/p/${product.id}/team`}>Add them in Team & Roles</Link> to group
        feature-specific context.
      </>
    ) : (
      <>{product.name} has no capabilities yet; the Product Manager or supervisor can add them in Team & Roles.</>
    );
  }
  return <>Optional. Pick the functional area this is about, or keep {WHOLE_PRODUCT} for context such as code style.</>;
}
