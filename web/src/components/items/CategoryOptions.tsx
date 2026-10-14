import { categories, categoryGroups, type CategoryGroup } from '../../lib/labels';

/**
 * Category options for a <Select>, grouped by the part of the product they
 * describe. Groups listed in `first` come first, e.g. Backend when adding
 * backend context.
 */
export function CategoryOptions({ first = [] }: { first?: CategoryGroup[] }) {
  const groups = [...categoryGroups].sort((a, b) => rank(first, a.id) - rank(first, b.id));
  return (
    <>
      <option value="">Choose a category</option>
      {groups.map((g) => (
        <optgroup key={g.id} label={g.label}>
          {categories
            .filter((c) => c.group === g.id)
            .map((c) => (
              <option key={c.id} value={c.id}>
                {c.label}
              </option>
            ))}
        </optgroup>
      ))}
    </>
  );
}

function rank(first: CategoryGroup[], id: CategoryGroup): number {
  const i = first.indexOf(id);
  return i < 0 ? first.length : i;
}
