import { Plus } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router';
import { apiSend } from '../../api/client';
import type { ProductDetail } from '../../api/types';
import { fieldError, useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { NewPersonForm } from '../../components/people/NewPersonForm';
import { Button, ButtonLink } from '../../components/ui/Button';
import { Field, FormError, Select, TextArea, TextInput } from '../../components/ui/Field';
import form from '../../components/ui/Form.module.css';
import { PageHeader } from '../../components/ui/PageHeader';

interface ProductForm {
  name: string;
  description: string;
  problem: string;
  targetUsers: string;
  goals: string;
  scope: string;
  nonGoals: string;
  productManagerId: string;
  supervisorId: string;
  supervisorTitle: string;
  capabilities: string;
}

const empty: ProductForm = {
  name: '',
  description: '',
  problem: '',
  targetUsers: '',
  goals: '',
  scope: '',
  nonGoals: '',
  productManagerId: '',
  supervisorId: '',
  supervisorTitle: 'Engineering Manager',
  capabilities: '',
};

const lines = (text: string) =>
  text
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean);

/** Client-side checks that mirror the server's required fields. */
export function validateProductForm(f: ProductForm): Record<string, string> {
  const errors: Record<string, string> = {};
  if (!f.name.trim()) errors.name = 'Name the product.';
  if (!f.description.trim()) errors.description = 'Describe the product in a sentence or two.';
  if (!f.problem.trim()) errors['brief.problem'] = 'Describe the problem the product solves.';
  if (!f.targetUsers.trim()) errors['brief.targetUsers'] = 'Describe who the product is for.';
  if (lines(f.goals).length === 0) errors['brief.goals'] = 'List at least one goal.';
  if (!f.productManagerId) errors.productManagerId = 'Choose the Product Manager.';
  if (!f.supervisorId) errors.supervisorId = 'Choose the supervisor.';
  else if (f.supervisorId === f.productManagerId) errors.supervisorId = 'The supervisor must be a different person from the Product Manager.';
  return errors;
}

export function CreateProductPage() {
  const navigate = useNavigate();
  const { people, reloadPeople } = useActor();
  const [values, setValues] = useState<ProductForm>(empty);
  const [localErrors, setLocalErrors] = useState<Record<string, string>>({});
  const [addingPerson, setAddingPerson] = useState(false);
  const submit = useSubmit();
  const humans = people.filter((p) => p.kind === 'human');

  const set = (key: keyof ProductForm) => (e: { target: { value: string } }) =>
    setValues((v) => ({ ...v, [key]: e.target.value }));
  const err = (field: string) => fieldError(submit.error, field, localErrors);

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault();
    const errors = validateProductForm(values);
    setLocalErrors(errors);
    if (Object.keys(errors).length > 0) return;
    const product = await submit.run(() =>
      apiSend<ProductDetail>('POST', '/api/products', {
        name: values.name,
        description: values.description,
        problem: values.problem,
        targetUsers: values.targetUsers,
        goals: lines(values.goals),
        scope: lines(values.scope),
        nonGoals: lines(values.nonGoals),
        productManagerId: values.productManagerId,
        supervisorId: values.supervisorId,
        supervisorTitle: values.supervisorTitle,
        capabilities: lines(values.capabilities).map((name) => ({ name, description: '' })),
      }),
    );
    if (product) {
      reloadPeople();
      navigate(`/p/${product.id}/overview`);
    }
  };

  const generalError = submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined;

  return (
    <div className={form.form}>
      <PageHeader
        eyebrow="New product"
        title="Create a product"
        description="A product is the root of its own context: team, roles, capabilities, reviews and a generated main context. The brief is maintained by the Product Manager."
      />

      <form onSubmit={onSubmit} className={form.form} noValidate aria-label="Create a product">
        <section className={form.section} aria-labelledby="product-basics">
          <h2 id="product-basics" className={form.sectionTitle}>
            Product
          </h2>
          <Field label="Name" required error={err('name')} hint="For example: Bill">
            {(p) => <TextInput {...p} value={values.name} onChange={set('name')} />}
          </Field>
          <Field label="Description" required error={err('description')}>
            {(p) => <TextArea {...p} rows={2} value={values.description} onChange={set('description')} />}
          </Field>
        </section>

        <section className={form.section} aria-labelledby="product-brief">
          <h2 id="product-brief" className={form.sectionTitle}>
            Product brief
          </h2>
          <Field label="Problem it solves" required error={err('brief.problem')}>
            {(p) => <TextArea {...p} rows={3} value={values.problem} onChange={set('problem')} />}
          </Field>
          <Field label="Target users" required error={err('brief.targetUsers')}>
            {(p) => <TextArea {...p} rows={2} value={values.targetUsers} onChange={set('targetUsers')} />}
          </Field>
          <Field label="Goals" required hint="One goal per line." error={err('brief.goals')}>
            {(p) => <TextArea {...p} rows={3} value={values.goals} onChange={set('goals')} />}
          </Field>
          <div className={form.row}>
            <Field label="Scope" hint="One entry per line." error={err('brief.scope')}>
              {(p) => <TextArea {...p} rows={3} value={values.scope} onChange={set('scope')} />}
            </Field>
            <Field label="Non-goals" hint="One entry per line." error={err('brief.nonGoals')}>
              {(p) => <TextArea {...p} rows={3} value={values.nonGoals} onChange={set('nonGoals')} />}
            </Field>
          </div>
          <Field label="Capabilities" hint="Functional areas within the product, one per line, e.g. Payments.">
            {(p) => <TextArea {...p} rows={3} value={values.capabilities} onChange={set('capabilities')} />}
          </Field>
        </section>

        <section className={form.section} aria-labelledby="product-leads">
          <h2 id="product-leads" className={form.sectionTitle}>
            Leadership
          </h2>
          <p className={form.sectionHint}>
            The Product Manager owns product direction and reviews business context. The supervisor governs context and
            reviews technical context.
          </p>
          <div className={form.row3}>
            <Field label="Product Manager" required error={err('productManagerId')}>
              {(p) => (
                <Select {...p} value={values.productManagerId} onChange={set('productManagerId')}>
                  <option value="">Choose a person</option>
                  {humans.map((person) => (
                    <option key={person.id} value={person.id}>
                      {person.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
            <Field label="Supervisor" required error={err('supervisorId')}>
              {(p) => (
                <Select {...p} value={values.supervisorId} onChange={set('supervisorId')}>
                  <option value="">Choose a person</option>
                  {humans.map((person) => (
                    <option key={person.id} value={person.id}>
                      {person.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
            <Field label="Supervisor title" error={err('supervisorTitle')}>
              {(p) => <TextInput {...p} value={values.supervisorTitle} onChange={set('supervisorTitle')} />}
            </Field>
          </div>
          {addingPerson ? (
            <NewPersonForm onCreated={() => setAddingPerson(false)} />
          ) : (
            <div>
              <Button size="sm" variant="ghost" icon={Plus} onClick={() => setAddingPerson(true)}>
                Someone missing? Add a person
              </Button>
            </div>
          )}
        </section>

        <FormError message={generalError} />
        <div className={`${form.actions} ${form.actionsEnd}`}>
          <ButtonLink to="/products" variant="ghost">
            Cancel
          </ButtonLink>
          <Button type="submit" variant="primary" busy={submit.submitting}>
            Create product
          </Button>
        </div>
      </form>
    </div>
  );
}
