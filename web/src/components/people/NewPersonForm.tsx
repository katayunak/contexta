import { UserPlus } from 'lucide-react';
import { useState } from 'react';
import { apiSend } from '../../api/client';
import type { Person } from '../../api/types';
import { fieldError, useSubmit } from '../../api/useSubmit';
import { useActor } from '../../app/actor';
import { Button } from '../ui/Button';
import { Field, FormError, TextInput } from '../ui/Field';
import form from '../ui/Form.module.css';

/**
 * Adds a person to the global people directory. Rendered as a field group
 * (not a <form>) so it can sit inside other forms.
 */
export function NewPersonForm({ onCreated }: { onCreated: (person: Person) => void }) {
  const { reloadPeople } = useActor();
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const submit = useSubmit();

  const create = async () => {
    const person = await submit.run(() => apiSend<Person>('POST', '/api/people', { name, email }));
    if (person) {
      setName('');
      setEmail('');
      reloadPeople();
      onCreated(person);
    }
  };

  return (
    <div role="group" className={form.form} aria-label="Add a person">
      <div className={form.row}>
        <Field label="Name" required error={fieldError(submit.error, 'name')}>
          {(p) => <TextInput {...p} value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" />}
        </Field>
        <Field label="Email" error={fieldError(submit.error, 'email')}>
          {(p) => <TextInput {...p} type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="off" />}
        </Field>
      </div>
      <FormError message={submit.error && submit.error.fields.length === 0 ? submit.error.message : undefined} />
      <div className={form.actions}>
        <Button icon={UserPlus} busy={submit.submitting} disabled={!name.trim()} onClick={create}>
          Add person
        </Button>
      </div>
    </div>
  );
}
