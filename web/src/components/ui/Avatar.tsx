import { Bot } from 'lucide-react';
import type { ActorKind } from '../../api/types';
import { initials } from '../../lib/format';
import styles from './Avatar.module.css';

const hues = ['violet', 'rose', 'indigo', 'sky', 'slate', 'green', 'amber', 'teal'] as const;

/** A stable color per person, so the same person looks the same everywhere. */
function hueFor(id: string): (typeof hues)[number] {
  let h = 0;
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return hues[h % hues.length]!;
}

export function Avatar({ person, size = 28 }: { person: { id: string; name: string; kind: ActorKind }; size?: number }) {
  const isAgent = person.kind === 'agent';
  return (
    <span
      className={styles.avatar}
      data-hue={isAgent ? 'agent' : hueFor(person.id)}
      style={{ width: size, height: size, fontSize: size * 0.4 }}
      aria-hidden="true"
    >
      {isAgent ? <Bot size={size * 0.55} /> : initials(person.name)}
    </span>
  );
}
