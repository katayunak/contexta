import { Pencil } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { apiSend } from '../../api/client';
import type { ProductDetail } from '../../api/types';
import { fieldError, useSubmit } from '../../api/useSubmit';
import { useShell } from '../../components/layout/shellContext';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { Field, FormError, TextArea, TextInput } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import styles from './BriefCard.module.css';

const toLines = (list: string[]) => list.join('\n');
const fromLines = (text: string) =>
  text
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean);

/** The product brief. Only the Product Manager can edit it. */
export function BriefCard({ onSaved }: { onSaved: () => void }) {
  const { product, isProductManager } = useShell();
  const [editing, setEditing] = useState(false);

  return (
    <Card
      title="Product brief"
      description={`Maintained by ${product.productManager.name}, Product Manager.`}
      actions={
        isProductManager && !editing ? (
          <Button size="sm" variant="ghost" icon={Pencil} onClick={() => setEditing(true)}>
            Edit
          </Button>
        ) : undefined
      }
    >
      {editing ? (
        <BriefForm
          product={product}
          onCancel={() => setEditing(false)}
          onSaved={() => {
            setEditing(false);
            onSaved();
          }}
        />
      ) : (
        <dl className={styles.brief}>
          <dt>Problem</dt>
          <dd>{product.brief.problem}</dd>
          <dt>Target users</dt>
          <dd>{product.brief.targetUsers}</dd>
          <dt>Goals</dt>
          <dd>
            <List items={product.brief.goals} />
          </dd>
          <dt>Scope</dt>
          <dd>
            <List items={product.brief.scope} empty="No scope listed." />
          </dd>
          <dt>Non-goals</dt>
          <dd>
            <List items={product.brief.nonGoals} empty="No non-goals listed." />
          </dd>
        </dl>
      )}
    </Card>
  );
}

function List({ items, empty }: { items: string[]; empty?: string }) {
  if (items.length === 0) return <span className={styles.empty}>{empty}</span>;
  return (
    <ul className={styles.list}>
      {items.map((i) => (
        <li key={i}>{i}</li>
      ))}
    </ul>
  );
}

function BriefForm({ product, onCancel, onSaved }: { product: ProductDetail; onCancel: () => void; onSaved: () => void }) {
  const [values, setValues] = useState({
    name: product.name,
    description: product.description,
    problem: product.brief.problem,
    targetUsers: product.brief.targetUsers,
    goals: toLines(product.brief.goals),
    scope: toLines(product.brief.scope),
    nonGoals: toLines(product.brief.nonGoals),
  });
  const submit = useSubmit();
  const set = (key: keyof typeof values) => (e: { target: { value: string } }) => setValues((v) => ({ ...v, [key]: e.target.value }));
  const err = (f: string) => fieldError(submit.error, f);

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    const saved = await submit.run(() =>
      apiSend('PUT', `/api/products/${product.id}/brief`, {
        name: values.name,
        description: values.description,
        problem: values.problem,
        targetUsers: values.targetUsers,
        goals: fromLines(values.goals),
        scope: fromLines(values.scope),
        nonGoals: fromLines(values.nonGoals),
      }),
    );
    if (saved) onSaved();
  };

  return (
    <form className={form.form} onSubmit={onSubmit} aria-label="Edit the product brief">
      <Field label="Name" required error={err('name')}>
        {(p) => <TextInput {...p} value={values.name} onChange={set('name')} />}
      </Field>
      <Field label="Description" required error={err('description')}>
        {(p) => <TextArea {...p} rows={2} value={values.description} onChange={set('description')} />}
      </Field>
      <Field label="Problem" required error={err('brief.problem')}>
        {(p) => <TextArea {...p} rows={3} value={values.problem} onChange={set('problem')} />}
      </Field>
      <Field label="Target users" required error={err('brief.targetUsers')}>
        {(p) => <TextArea {...p} rows={2} value={values.targetUsers} onChange={set('targetUsers')} />}
      </Field>
      <Field label="Goals" required hint="One per line." error={err('brief.goals')}>
        {(p) => <TextArea {...p} rows={3} value={values.goals} onChange={set('goals')} />}
      </Field>
      <Field label="Scope" hint="One per line.">
        {(p) => <TextArea {...p} rows={3} value={values.scope} onChange={set('scope')} />}
      </Field>
      <Field label="Non-goals" hint="One per line.">
        {(p) => <TextArea {...p} rows={3} value={values.nonGoals} onChange={set('nonGoals')} />}
      </Field>
      <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
      <div className={form.actions}>
        <Button type="submit" variant="primary" size="sm" busy={submit.submitting}>
          Save brief
        </Button>
        <Button size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
