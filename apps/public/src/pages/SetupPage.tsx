import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const schema = z.object({
  bootstrapToken: z.string().min(8, 'Bootstrap token required'),
  displayName: z.string().min(2),
});

type Values = z.infer<typeof schema>;

export function SetupPage() {
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema) });

  return (
    <DemoPage
      title="Owner setup"
      description="One-time bootstrap. Registration disables after the owner is created."
      emptyTitle="Setup already complete"
      emptyDescription="This deployment already has an owner. Use recovery if you lost access."
    >
      <form
        className="space-y-4"
        onSubmit={handleSubmit(() => {
          /* wire to core-api later */
        })}
      >
        <label className="block text-sm">
          <span className="text-text-muted">Bootstrap token</span>
          <input
            className="mt-1 w-full rounded-geo border border-border bg-surface px-3 py-2 font-mono text-text"
            autoComplete="off"
            {...register('bootstrapToken')}
          />
          {errors.bootstrapToken ? (
            <span className="mt-1 block text-xs text-critical">{errors.bootstrapToken.message}</span>
          ) : null}
        </label>
        <label className="block text-sm">
          <span className="text-text-muted">Display name</span>
          <input
            className="mt-1 w-full rounded-geo border border-border bg-surface px-3 py-2 text-text"
            {...register('displayName')}
          />
        </label>
        <Button type="submit">Create owner & register passkey</Button>
      </form>
    </DemoPage>
  );
}
