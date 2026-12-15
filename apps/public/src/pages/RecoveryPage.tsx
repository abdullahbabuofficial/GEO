import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { api, isApiClientError } from '@geo/api-client';
import { APP_ROUTES, PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const schema = z.object({
  code: z.string().min(8, 'Recovery code required'),
});

type Values = z.infer<typeof schema>;

export function RecoveryPage() {
  const navigate = useNavigate();
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema) });

  const recoveryMut = useMutation({
    mutationFn: async (values: Values) => {
      setStatus('Verifying recovery code…');
      return api.auth.recovery({ code: values.code.trim() });
    },
    onSuccess: () => {
      setStatus('Recovery accepted — session restored');
      try {
        window.location.assign(APP_ROUTES.home);
      } catch {
        navigate(PUBLIC_ROUTES.login);
      }
    },
    onError: (err) => {
      setStatus(null);
      setError(
        isApiClientError(err)
          ? `${err.message}${err.code ? ` (${err.code})` : ''}`
          : 'Recovery failed',
      );
    },
  });

  return (
    <DemoPage
      title="Recovery"
      description="Recovery requires an approved offline recovery code. A successful code restores the owner session so you can register a new passkey from Security."
      derivedState="active"
      hideSwitcher
    >
      <form
        className="space-y-3"
        onSubmit={handleSubmit((values) => {
          setError(null);
          recoveryMut.mutate(values);
        })}
      >
        <label className="block text-sm">
          <span className="text-text-muted">Recovery code</span>
          <input
            className="mt-1 w-full rounded-geo border border-border bg-surface px-3 py-2 font-mono text-sm text-text"
            placeholder="Recovery code"
            autoComplete="off"
            {...register('code')}
          />
          {errors.code ? (
            <span className="mt-1 block text-xs text-critical">{errors.code.message}</span>
          ) : null}
        </label>
        <Button type="submit" variant="secondary" disabled={recoveryMut.isPending}>
          {recoveryMut.isPending ? 'Verifying…' : 'Verify recovery code'}
        </Button>
        {status ? <p className="text-sm text-text-muted">{status}</p> : null}
        {error ? <p className="text-sm text-critical">{error}</p> : null}
        <p className="text-sm text-text-muted">
          Back to{' '}
          <Link className="text-accent underline-offset-2 hover:underline" to={PUBLIC_ROUTES.login}>
            passkey sign-in
          </Link>
          .
        </p>
      </form>
    </DemoPage>
  );
}
