import { useActor } from '../../app/actor';
import { Avatar } from '../ui/Avatar';
import styles from './ActorSwitcher.module.css';

interface ActorSwitcherProps {
  /** When set, people are grouped by membership in this product and show their roles. */
  productId?: string;
}

/**
 * Chooses who the user acts as. This is a demo identity: there is no sign-in
 * yet, and the server enforces what the chosen person may do.
 */
export function ActorSwitcher({ productId }: ActorSwitcherProps) {
  const { people, actor, actorId, setActorId } = useActor();
  if (people.length === 0) return null;

  const rolesIn = (personId: string) => {
    const p = people.find((x) => x.id === personId);
    return p?.products.find((pp) => pp.productId === productId);
  };
  const members = productId ? people.filter((p) => rolesIn(p.id)) : people;
  const others = productId ? people.filter((p) => !rolesIn(p.id)) : [];
  const label = (personId: string, name: string) => {
    const pp = rolesIn(personId);
    if (!pp) return name;
    return `${name} — ${pp.roles.map((r) => r.name).join(', ')}`;
  };
  const current = actor && productId ? rolesIn(actor.id) : undefined;

  return (
    <div className={styles.switcher} title="Demo identity: Contexta has no sign-in yet.">
      {actor && <Avatar person={actor} size={26} />}
      <div className={styles.text}>
        <label htmlFor="actor-switcher" className={styles.label}>
          Acting as
        </label>
        <select
          id="actor-switcher"
          className={styles.select}
          value={actorId ?? ''}
          onChange={(e) => setActorId(e.target.value)}
        >
          {productId ? (
            <>
              <optgroup label="Team members">
                {members.map((p) => (
                  <option key={p.id} value={p.id}>
                    {label(p.id, p.name)}
                  </option>
                ))}
              </optgroup>
              {others.length > 0 && (
                <optgroup label="Not on this team">
                  {others.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                </optgroup>
              )}
            </>
          ) : (
            members.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))
          )}
        </select>
        {productId && actor && !current && <span className={styles.warning}>Not a member of this product</span>}
      </div>
    </div>
  );
}
