import { Controller, useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { Button, Switch, useToast } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const schema = z.object({
  displayName: z.string().min(2, 'Name required'),
  alertEmail: z.string().email('Valid email required'),
  quietHours: z.boolean(),
});

type FormValues = z.infer<typeof schema>;

export function SettingsPage() {
  const toast = useToast();
  const {
    register,
    control,
    handleSubmit,
    formState: { errors },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      displayName: 'Owner',
      alertEmail: 'owner@example.com',
      quietHours: true,
    },
  });

  return (
    <DemoPage title="Settings" description="Owner preferences for the command center.">
      <form
        className="max-w-md space-y-4"
        onSubmit={handleSubmit(() => {
          toast.push({ title: 'Saved', description: 'Preferences updated (mock).', tone: 'success' });
        })}
      >
        <label className="block text-sm">
          <span className="text-text-muted">Display name</span>
          <input
            className="mt-1 w-full rounded-geo border border-border bg-surface-elevated px-3 py-2 text-text"
            {...register('displayName')}
          />
          {errors.displayName ? (
            <span className="mt-1 block text-xs text-critical">{errors.displayName.message}</span>
          ) : null}
        </label>
        <label className="block text-sm">
          <span className="text-text-muted">Alert email</span>
          <input
            className="mt-1 w-full rounded-geo border border-border bg-surface-elevated px-3 py-2 text-text"
            {...register('alertEmail')}
          />
          {errors.alertEmail ? (
            <span className="mt-1 block text-xs text-critical">{errors.alertEmail.message}</span>
          ) : null}
        </label>
        <label className="flex items-center justify-between rounded-geo border border-border bg-surface px-4 py-3">
          <span className="text-sm text-text">Quiet hours</span>
          <Controller
            name="quietHours"
            control={control}
            render={({ field }) => (
              <Switch checked={field.value} onCheckedChange={field.onChange} />
            )}
          />
        </label>
        <Button type="submit">Save</Button>
      </form>
    </DemoPage>
  );
}
