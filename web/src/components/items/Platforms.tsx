import { Layers, Monitor, Server, Smartphone, TabletSmartphone, type LucideIcon } from 'lucide-react';
import { useId } from 'react';
import type { Platform } from '../../api/types';
import { normalizePlatforms, platformLabel, platforms as allPlatforms, type PlatformSection } from '../../lib/labels';
import { Badge } from '../ui/Badge';
import styles from './Platforms.module.css';

export const platformIcon: Record<PlatformSection, LucideIcon> = {
  shared: Layers,
  backend: Server,
  frontend: Monitor,
  android: Smartphone,
  ios: TabletSmartphone,
};

/** "Backend", "Android and iOS", or "every platform" for shared context. */
export function describePlatforms(platforms: Platform[]): string {
  if (platforms.length === 0) return 'every platform';
  const names = platforms.map((p) => platformLabel[p]);
  return names.length === 1 ? names[0]! : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`;
}

/**
 * Badges for the platforms an item is specific to. Shared items show nothing
 * in lists, where most context is shared; pass showShared to say so explicitly.
 */
export function PlatformBadges({ platforms, showShared = false }: { platforms: Platform[]; showShared?: boolean }) {
  if (platforms.length === 0) {
    return showShared ? (
      <Badge icon={Layers} title="Applies to every platform">
        Shared
      </Badge>
    ) : null;
  }
  return (
    <>
      {platforms.map((p) => (
        <Badge key={p} tone="accent" icon={platformIcon[p]} title={`Specific to ${platformLabel[p]}`}>
          {platformLabel[p]}
        </Badge>
      ))}
    </>
  );
}

interface PlatformPickerProps {
  value: Platform[];
  onChange: (platforms: Platform[]) => void;
  error?: string;
  legend?: string;
}

/** Checkboxes for the platforms an item is specific to. None means shared. */
export function PlatformPicker({ value, onChange, error, legend = 'Platforms' }: PlatformPickerProps) {
  const hintId = useId();
  const toggle = (p: Platform) => onChange(normalizePlatforms(value.includes(p) ? value.filter((x) => x !== p) : [...value, p]));
  return (
    <fieldset className={styles.picker} aria-describedby={hintId}>
      <legend>{legend}</legend>
      <div className={styles.options}>
        {allPlatforms.map((p) => {
          const Icon = platformIcon[p.id];
          const checked = value.includes(p.id);
          return (
            <label key={p.id} className={styles.option} data-checked={checked || undefined} title={p.description}>
              <input type="checkbox" checked={checked} onChange={() => toggle(p.id)} />
              <Icon size={14} aria-hidden="true" />
              {p.label}
            </label>
          );
        })}
      </div>
      <p id={hintId} className={styles.hint}>
        {value.length === 0 ? 'None selected: shared by every platform.' : `Specific to ${describePlatforms(value)}.`}
      </p>
      {error && (
        <p className={styles.error} role="alert">
          {error}
        </p>
      )}
    </fieldset>
  );
}
