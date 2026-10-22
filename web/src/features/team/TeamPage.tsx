import { Crown, HardDrive, Pencil, Plus, ShieldCheck, UserMinus, UserPlus } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { apiSend } from '../../api/client';
import type { Member, ProductDetail, Team } from '../../api/types';
import { fieldError, useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { useShell } from '../../components/layout/shellContext';
import { NewPersonForm } from '../../components/people/NewPersonForm';
import { Avatar } from '../../components/ui/Avatar';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { Field, FormError, Select, TextInput } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { PageHeader } from '../../components/ui/PageHeader';
import styles from './TeamPage.module.css';

export function TeamPage() {
  const { product, isLead } = useShell();
  return (
    <div className={styles.page}>
      <PageHeader
        eyebrow={product.name}
        title="Team & Roles"
        description="Roles describe responsibilities in this product. They do not limit what someone can contribute: a backend developer can propose an API contract, a technical decision or an operational constraint."
      />
      {!isLead && (
        <p className={styles.readOnly} role="note">
          Only the Product Manager ({product.productManager.name}) or the {product.supervisorTitle} ({product.supervisor.name}) can
          change the team, roles and capabilities. Switch who you act as in the top bar to try it.
        </p>
      )}
      <div className={styles.columns}>
        <div className={styles.main}>
          <LeadershipCard />
          <MembersCard />
        </div>
        <div className={styles.aside}>
          <RolesCard />
          <LocalOnlyCard />
          <CapabilitiesCard />
        </div>
      </div>
    </div>
  );
}

function useProductMutation() {
  const { product, refreshProduct } = useShell();
  const { reloadPeople } = useActor();
  const submit = useSubmit();
  const mutate = async (method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown) => {
    const result = await submit.run(() => apiSend<ProductDetail>(method, `/api/products/${product.id}${path}`, body));
    if (result) {
      refreshProduct();
      reloadPeople();
    }
    return result;
  };
  return { ...submit, mutate };
}

function LeadershipCard() {
  const { product, isLead } = useShell();
  const { people } = useActor();
  const [editing, setEditing] = useState(false);
  const [values, setValues] = useState({
    productManagerId: product.productManager.id,
    supervisorId: product.supervisor.id,
    supervisorTitle: product.supervisorTitle,
  });
  const m = useProductMutation();

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (await m.mutate('PUT', '/leadership', values)) setEditing(false);
  };

  return (
    <Card
      title="Leadership"
      description="The Product Manager owns product direction and reviews business context. The supervisor governs context and reviews technical context."
      actions={
        isLead && !editing ? (
          <Button size="sm" variant="ghost" icon={Pencil} onClick={() => setEditing(true)}>
            Change
          </Button>
        ) : undefined
      }
    >
      {editing ? (
        <form className={form.form} onSubmit={onSubmit} aria-label="Change leadership">
          <div className={form.row3}>
            <Field label="Product Manager" error={fieldError(m.error, 'productManagerId')}>
              {(p) => (
                <Select {...p} value={values.productManagerId} onChange={(e) => setValues((v) => ({ ...v, productManagerId: e.target.value }))}>
                  {people.filter((x) => x.kind === 'human').map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
            <Field label="Supervisor" error={fieldError(m.error, 'supervisorId')}>
              {(p) => (
                <Select {...p} value={values.supervisorId} onChange={(e) => setValues((v) => ({ ...v, supervisorId: e.target.value }))}>
                  {people.filter((x) => x.kind === 'human').map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
            <Field label="Supervisor title" error={fieldError(m.error, 'supervisorTitle')}>
              {(p) => <TextInput {...p} value={values.supervisorTitle} onChange={(e) => setValues((v) => ({ ...v, supervisorTitle: e.target.value }))} />}
            </Field>
          </div>
          <FormError message={m.error && m.error.fields.length === 0 ? m.error.message : undefined} />
          <div className={form.actions}>
            <Button type="submit" variant="primary" size="sm" busy={m.submitting}>
              Save leadership
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setEditing(false)}>
              Cancel
            </Button>
          </div>
        </form>
      ) : (
        <ul className={styles.leads}>
          <li>
            <Avatar person={product.productManager} size={34} />
            <div>
              <p className={styles.leadRole}>
                <Crown size={13} aria-hidden="true" /> Product Manager
              </p>
              <p className={styles.leadName}>{product.productManager.name}</p>
            </div>
          </li>
          <li>
            <Avatar person={product.supervisor} size={34} />
            <div>
              <p className={styles.leadRole}>
                <ShieldCheck size={13} aria-hidden="true" /> Supervisor · {product.supervisorTitle}
              </p>
              <p className={styles.leadName}>{product.supervisor.name}</p>
            </div>
          </li>
        </ul>
      )}
    </Card>
  );
}

function MembersCard() {
  const { product, isLead } = useShell();
  const { people } = useActor();
  const [adding, setAdding] = useState(false);
  const nonMembers = people.filter((p) => !product.team.some((m) => m.person.id === p.id));

  return (
    <Card
      title="Members"
      description={`${product.team.length} people with roles in ${product.name}. People can hold different roles in different products.`}
      actions={
        isLead && !adding ? (
          <Button size="sm" icon={UserPlus} onClick={() => setAdding(true)}>
            Add member
          </Button>
        ) : undefined
      }
    >
      {adding && <AddMemberForm candidates={nonMembers} onDone={() => setAdding(false)} />}
      <ul className={styles.members}>
        {product.team.map((m) => (
          <MemberRow key={m.person.id} member={m} />
        ))}
      </ul>
    </Card>
  );
}

function MemberRow({ member }: { member: Member }) {
  const { isLead } = useShell();
  const [editing, setEditing] = useState(false);
  const [roles, setRoles] = useState(member.roles.map((r) => r.id));
  const m = useProductMutation();

  const save = async () => {
    if (await m.mutate('PUT', `/members/${member.person.id}`, { roles })) setEditing(false);
  };
  const remove = () => m.mutate('DELETE', `/members/${member.person.id}`);

  return (
    <li className={styles.member}>
      <div className={styles.memberMain}>
        <Avatar person={member.person} />
        <div className={styles.memberText}>
          <p className={styles.memberName}>
            {member.person.name}
            {member.isProductManager && <Badge tone="accent">Product Manager</Badge>}
            {member.isSupervisor && <Badge tone="accent">Supervisor</Badge>}
            {member.person.kind === 'agent' && <Badge tone="accent">Agent</Badge>}
          </p>
          {!editing && (
            <p className={styles.memberRoles}>
              {member.roles.map((r) => r.name).join(', ')} · owns {member.ownedItems} approved{' '}
              {member.ownedItems === 1 ? 'item' : 'items'}
            </p>
          )}
        </div>
        {isLead && !editing && (
          <div className={styles.memberActions}>
            <Button size="sm" variant="ghost" icon={Pencil} onClick={() => setEditing(true)} aria-label={`Edit roles of ${member.person.name}`}>
              Roles
            </Button>
            {!member.isProductManager && !member.isSupervisor && (
              <Button size="sm" variant="ghost" icon={UserMinus} onClick={remove} busy={m.submitting} aria-label={`Remove ${member.person.name}`}>
                Remove
              </Button>
            )}
          </div>
        )}
      </div>
      {editing && (
        <div className={styles.memberEdit}>
          <RoleCheckboxes value={roles} onChange={setRoles} legend={`Roles of ${member.person.name}`} />
          <div className={form.actions}>
            <Button size="sm" variant="primary" onClick={save} busy={m.submitting}>
              Save roles
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setEditing(false)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
      <FormError message={m.error ? (m.error.fields[0]?.message ?? m.error.message) : undefined} />
    </li>
  );
}

function AddMemberForm({ candidates, onDone }: { candidates: { id: string; name: string }[]; onDone: () => void }) {
  const [personId, setPersonId] = useState('');
  const [roles, setRoles] = useState<string[]>([]);
  const [creating, setCreating] = useState(false);
  const m = useProductMutation();

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (await m.mutate('PUT', `/members/${personId}`, { roles })) onDone();
  };

  return (
    <form className={`${form.form} ${styles.addForm}`} onSubmit={onSubmit} aria-label="Add a member">
      <Field label="Person" required>
        {(p) => (
          <Select {...p} value={personId} onChange={(e) => setPersonId(e.target.value)}>
            <option value="">Choose a person</option>
            {candidates.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
        )}
      </Field>
      {creating ? (
        <NewPersonForm
          onCreated={(person) => {
            setPersonId(person.id);
            setCreating(false);
          }}
        />
      ) : (
        <div>
          <Button size="sm" variant="ghost" icon={Plus} onClick={() => setCreating(true)}>
            Add someone new
          </Button>
        </div>
      )}
      <RoleCheckboxes value={roles} onChange={setRoles} legend="Roles in this product" />
      <FormError message={m.error ? (m.error.fields[0]?.message ?? m.error.message) : undefined} />
      <div className={form.actions}>
        <Button type="submit" variant="primary" size="sm" busy={m.submitting} disabled={!personId || roles.length === 0}>
          Add to team
        </Button>
        <Button size="sm" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

function RoleCheckboxes({ value, onChange, legend }: { value: string[]; onChange: (roles: string[]) => void; legend: string }) {
  const { product } = useShell();
  const toggle = (id: string) => onChange(value.includes(id) ? value.filter((r) => r !== id) : [...value, id]);
  return (
    <fieldset className={styles.roles}>
      <legend>{legend}</legend>
      {product.roles.map((r) => (
        <label key={r.id} className={styles.roleOption}>
          <input type="checkbox" checked={value.includes(r.id)} onChange={() => toggle(r.id)} />
          {r.name}
          {r.custom && <span className={styles.custom}>custom</span>}
        </label>
      ))}
    </fieldset>
  );
}

function RolesCard() {
  const { product, isLead } = useShell();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [team, setTeam] = useState<Team | ''>('');
  const m = useProductMutation();

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (await m.mutate('POST', '/roles', { name, description, team })) {
      setName('');
      setDescription('');
      setTeam('');
    }
  };

  return (
    <Card
      title="Roles"
      description="Standard templates plus roles defined for this product. The Product Manager supervises the product team, the Engineering Manager the tech team: each approves its team's role instructions."
    >
      <ul className={styles.roleList}>
        {product.roles.map((r) => (
          <li key={r.id}>
            <p className={styles.roleName}>
              {r.name}
              {r.custom && <Badge tone="info">Custom</Badge>}
              <Badge tone={r.team ? 'neutral' : 'warn'}>{r.teamTitle}</Badge>
              <span className={styles.roleCount}>{r.memberCount}</span>
            </p>
            {r.description && <p className={styles.roleDescription}>{r.description}</p>}
            {!r.team && (isLead ? <PickTeam roleId={r.id} roleName={r.name} /> : <p className={styles.roleDescription}>A lead picks its team before its instructions can be generated.</p>)}
          </li>
        ))}
      </ul>
      {isLead && product.missingTemplates.length > 0 && <AddTemplates />}
      {isLead && (
        <form className={`${form.form} ${styles.inlineForm}`} onSubmit={onSubmit} aria-label="Add a custom role">
          <Field label="New custom role" error={fieldError(m.error, 'name')}>
            {(p) => <TextInput {...p} value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Payments Analyst" />}
          </Field>
          <Field label="Responsibilities">
            {(p) => <TextInput {...p} value={description} onChange={(e) => setDescription(e.target.value)} />}
          </Field>
          <Field label="Team" hint="The Product Manager supervises the product team, the Engineering Manager the tech team." error={fieldError(m.error, 'team')}>
            {(p) => (
              <Select {...p} value={team} onChange={(e) => setTeam(e.target.value as Team | '')}>
                <option value="">Choose…</option>
                <option value="product">Product team</option>
                <option value="tech">Tech team</option>
              </Select>
            )}
          </Field>
          <FormError message={m.error && m.error.fields.length === 0 ? m.error.message : undefined} />
          <div>
            <Button type="submit" size="sm" icon={Plus} busy={m.submitting} disabled={!name.trim() || !team}>
              Add role
            </Button>
          </div>
        </form>
      )}
    </Card>
  );
}

function CapabilitiesCard() {
  const { product, isLead } = useShell();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const m = useProductMutation();

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (await m.mutate('POST', '/capabilities', { name, description })) {
      setName('');
      setDescription('');
    }
  };

  return (
    <Card title="Capabilities" description="Functional areas within the product. Context items belong to one capability.">
      {product.capabilities.length === 0 ? (
        <p className={styles.empty}>No capabilities yet.</p>
      ) : (
        <ul className={styles.roleList}>
          {product.capabilities.map((c) => (
            <li key={c.id}>
              <p className={styles.roleName}>
                {c.name}
                <span className={styles.roleCount}>{c.itemCount} items</span>
              </p>
              {c.description && <p className={styles.roleDescription}>{c.description}</p>}
            </li>
          ))}
        </ul>
      )}
      {isLead && (
        <form className={`${form.form} ${styles.inlineForm}`} onSubmit={onSubmit} aria-label="Add a capability">
          <Field label="New capability" error={fieldError(m.error, 'name')}>
            {(p) => <TextInput {...p} value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Payments" />}
          </Field>
          <Field label="Description">
            {(p) => <TextInput {...p} value={description} onChange={(e) => setDescription(e.target.value)} />}
          </Field>
          <FormError message={m.error && m.error.fields.length === 0 ? m.error.message : undefined} />
          <div>
            <Button type="submit" size="sm" icon={Plus} busy={m.submitting} disabled={!name.trim()}>
              Add capability
            </Button>
          </div>
        </form>
      )}
    </Card>
  );
}

/** A custom role saved before teams existed gets the team a lead picks, once. */
function PickTeam({ roleId, roleName }: { roleId: string; roleName: string }) {
  const [team, setTeam] = useState<Team | ''>('');
  const m = useProductMutation();
  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    await m.mutate('PUT', `/roles/${encodeURIComponent(roleId)}/team`, { team });
  };
  return (
    <form className={`${form.form} ${styles.inlineForm}`} onSubmit={onSubmit} aria-label={`Pick the team of ${roleName}`}>
      <Field
        label={`Team of ${roleName}`}
        hint="Saved before teams existed. Its instructions can't be generated until a lead picks its team, and the team can't be changed afterwards."
        error={fieldError(m.error, 'team')}
      >
        {(p) => (
          <Select {...p} value={team} onChange={(e) => setTeam(e.target.value as Team | '')}>
            <option value="">Choose…</option>
            <option value="product">Product team</option>
            <option value="tech">Tech team</option>
          </Select>
        )}
      </Field>
      <FormError message={m.error && m.error.fields.length === 0 ? m.error.message : undefined} />
      <div>
        <Button type="submit" size="sm" busy={m.submitting} disabled={!team}>
          Set team
        </Button>
      </div>
    </form>
  );
}

/** Template roles the product doesn't have yet, such as the Associate Product Manager for older products. */
function AddTemplates() {
  const { product } = useShell();
  const m = useProductMutation();
  const [adding, setAdding] = useState<string>();
  const add = async (id: string) => {
    setAdding(id);
    await m.mutate('POST', '/roles', { template: id });
    setAdding(undefined);
  };
  return (
    <div className={styles.templates}>
      <p className={styles.templatesTitle}>Template roles not in {product.name} yet</p>
      <ul className={styles.roleList}>
        {product.missingTemplates.map((t) => (
          <li key={t.id}>
            <p className={styles.roleName}>
              {t.name}
              <Badge tone="neutral">{t.teamTitle}</Badge>
            </p>
            {t.description && <p className={styles.roleDescription}>{t.description}</p>}
            <div>
              <Button size="sm" icon={Plus} onClick={() => add(t.id)} busy={adding === t.id} aria-label={`Add the ${t.name} role`}>
                Add role
              </Button>
            </div>
          </li>
        ))}
      </ul>
      <FormError message={m.error?.message} />
    </div>
  );
}

/**
 * A local-only product is never sent to an AI provider, and the server
 * refuses to listen beyond this machine while one exists. Leads set it.
 */
function LocalOnlyCard() {
  const { product, isLead } = useShell();
  const m = useProductMutation();
  const [confirming, setConfirming] = useState(false);
  const set = async (localOnly: boolean) => {
    if (await m.mutate('PUT', '/local-only', { localOnly })) setConfirming(false);
  };
  return (
    <Card
      title="Local-only"
      description="A local-only product is never sent to an AI provider: Generate, Fix and Update are refused, and the rules-engine views and exports work as with AI off. While one exists, the server refuses to listen beyond this machine."
    >
      <p className={styles.localOnly}>
        <HardDrive size={14} aria-hidden="true" />
        {product.localOnly ? `${product.name} is local-only.` : `${product.name} can be sent to the configured AI provider when a lead or a role's member asks.`}
      </p>
      {isLead &&
        (product.localOnly ? (
          confirming ? (
            <div className={form.form}>
              <p className={styles.roleDescription}>
                Allow AI providers for {product.name}? Its approved context is sent to the configured provider whenever someone generates,
                fixes or updates a document, after the data notice.
              </p>
              <div className={form.actions}>
                <Button size="sm" variant="danger" onClick={() => set(false)} busy={m.submitting}>
                  Allow AI providers
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setConfirming(false)} disabled={m.submitting}>
                  Cancel
                </Button>
              </div>
            </div>
          ) : (
            <div>
              <Button size="sm" onClick={() => setConfirming(true)}>
                Allow AI providers…
              </Button>
            </div>
          )
        ) : (
          <div>
            <Button size="sm" icon={HardDrive} onClick={() => set(true)} busy={m.submitting}>
              Make it local-only
            </Button>
          </div>
        ))}
      <FormError message={m.error?.message} />
    </Card>
  );
}
