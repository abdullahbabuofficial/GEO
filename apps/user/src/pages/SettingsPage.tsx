import { useEffect } from 'react';
import { Controller, useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isAuthMe,
  type ThemePreference,
} from '@geo/api-client';
import { Button, Switch, useTheme, useToast } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const schema = z.object({
  displayName: z.string().min(2, 'Name required'),
  alertEmail: z.string().email('Valid email required').or(z.literal('')),
  quietHours: z.boolean(),
  theme: z.enum(['dark', 'light', 'system']),
});

type FormValues = z.infer<typeof schema>;

export function SettingsPage() {
  const toast = useToast();
  const { setTheme } = useTheme();
  const qc = useQueryClient();
  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
  });

  const me = meQ.data && isAuthMe(meQ.data) ? meQ.data : undefined;
  const settings = (me?.settings ?? {}) as Record<string, unknown>;

  const {
    register,
    control,
    handleSubmit,
    reset,
    formState: { errors, isDirty, dirtyFields },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      displayName: 'Owner',
      alertEmail: '',
      quietHours: false,
      theme: 'system',
    },
  });

  useEffect(() => {
    if (!me) return;
    reset({
      displayName: me.display_name || 'Owner',
      alertEmail: typeof settings.alert_email === 'string' ? settings.alert_email : '',
      quietHours: Boolean(settings.quiet_hours),
      theme: (me.theme_preference as ThemePreference) || 'system',
    });
  }, [me, reset, settings.alert_email, settings.quiet_hours]);

  const saveM = useMutation({
    mutationFn: ({ values }: { values: FormValues; themeChanged: boolean }) =>
      api.auth.updateProfile({
        display_name: values.displayName,
        theme_preference: values.theme,
        settings: {
          alert_email: values.alertEmail,
          quiet_hours: values.quietHours,
        },
      }),
    onSuccess: (_data, { values, themeChanged }) => {
      if (themeChanged) {
        setTheme(values.theme);
      }
      void qc.invalidateQueries({ queryKey: ['auth', 'me'] });
      toast.push({ title: 'Saved', description: 'Preferences updated.', tone: 'success' });
    },
    onError: (err) => {
      toast.push({
        title: 'Save failed',
        description: isApiClientError(err) ? err.message : 'Could not update preferences.',
        tone: 'critical',
      });
    },
  });

  const signedOut = meQ.isSuccess && !me;
  const derivedState = deriveViewState([meQ], signedOut);

  return (
    <DemoPage
      title="Settings"
      description="Owner preferences for the command center."
      derivedState={derivedState}
      onRetry={() => void meQ.refetch()}
      emptyTitle="Sign in required"
      emptyDescription="Complete setup or log in to edit preferences. Use Passkey sign-in from the public app."
    >
      <form
        className="max-w-md space-y-4"
        onSubmit={handleSubmit((values) => {
          if (!me) return;
          saveM.mutate({ values, themeChanged: Boolean(dirtyFields.theme) });
        })}
      >
        <label className="block text-sm">
          <span className="text-text-muted">Display name</span>
          <input
            className="mt-1 min-h-11 w-full rounded-geo border border-border bg-surface-elevated px-3 py-2 text-text"
            aria-invalid={errors.displayName ? true : undefined}
            aria-describedby={errors.displayName ? 'display-name-error' : undefined}
            {...register('displayName')}
          />
          {errors.displayName ? (
            <span id="display-name-error" role="alert" className="mt-1 block text-xs text-critical">
              {errors.displayName.message}
            </span>
          ) : null}
        </label>
        <label className="block text-sm">
          <span className="text-text-muted">Alert email</span>
          <input
            className="mt-1 min-h-11 w-full rounded-geo border border-border bg-surface-elevated px-3 py-2 text-text"
            type="email"
            aria-invalid={errors.alertEmail ? true : undefined}
            aria-describedby={errors.alertEmail ? 'alert-email-error' : undefined}
            {...register('alertEmail')}
          />
          {errors.alertEmail ? (
            <span id="alert-email-error" role="alert" className="mt-1 block text-xs text-critical">
              {errors.alertEmail.message}
            </span>
          ) : null}
        </label>
        <label className="block text-sm">
          <span className="text-text-muted">Theme</span>
          <select
            className="mt-1 min-h-11 w-full rounded-geo border border-border bg-surface-elevated px-3 py-2 text-text"
            {...register('theme')}
          >
            <option value="system">System</option>
            <option value="dark">Dark</option>
            <option value="light">Light</option>
          </select>
        </label>
        <label className="flex min-h-11 items-center justify-between gap-4 rounded-geo border border-border bg-surface px-4 py-3">
          <span className="text-sm text-text">Quiet hours</span>
          <Controller
            name="quietHours"
            control={control}
            render={({ field }) => (
              <Switch checked={field.value} onCheckedChange={field.onChange} />
            )}
          />
        </label>
        <Button type="submit" size="md" className="min-h-11" disabled={saveM.isPending || !isDirty}>
          {saveM.isPending ? 'Saving…' : 'Save'}
        </Button>
      </form>
    </DemoPage>
  );
}

