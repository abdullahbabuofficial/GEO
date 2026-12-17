import { mkdirSync } from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";

export const ownerStatePath = path.join(__dirname, "..", ".auth", "owner.json");

export async function attachVirtualAuthenticator(page: Page): Promise<void> {
  const client = await page.context().newCDPSession(page);
  await client.send("WebAuthn.enable");
  await client.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });
}

/** Bootstrap a fresh database, or sign in when setup is already complete. */
export async function ensureOwnerSession(page: Page, bootstrapToken: string): Promise<void> {
  await attachVirtualAuthenticator(page);
  const result = await page.evaluate(async (token) => {
    const b64url = (bytes: ArrayBuffer) => {
      const bin = String.fromCharCode(...new Uint8Array(bytes));
      return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
    };
    const b64urlToBuf = (value: string) => {
      const pad = value.length % 4 === 0 ? "" : "=".repeat(4 - (value.length % 4));
      const bin = atob(value.replace(/-/g, "+").replace(/_/g, "/") + pad);
      const out = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i += 1) out[i] = bin.charCodeAt(i);
      return out.buffer;
    };
    const csrf = () =>
      decodeURIComponent(document.cookie.match(/(?:^|; )geo_csrf=([^;]*)/)?.[1] ?? "");
    const headers = () => {
      const h: Record<string, string> = { "Content-Type": "application/json" };
      const tokenValue = csrf();
      if (tokenValue) h["X-CSRF-Token"] = tokenValue;
      return h;
    };
    const read = async (res: Response) => {
      const text = await res.text();
      let body: unknown = text;
      try {
        body = text ? JSON.parse(text) : null;
      } catch {
        body = text;
      }
      return { ok: res.ok, status: res.status, body };
    };

    try {
    await fetch("/api/v1/auth/me", { credentials: "include" });
    const me = await read(await fetch("/api/v1/auth/me", { credentials: "include" }));
    if (me.ok && (me.body as { authenticated?: boolean })?.authenticated) {
      return { ok: true, via: "existing" };
    }

    const setup = await read(
      await fetch("/api/v1/auth/setup/options", {
        method: "POST",
        credentials: "include",
        headers: headers(),
        body: JSON.stringify({ bootstrap_token: token, display_name: "Owner" }),
      }),
    );

    if (setup.ok) {
      const options = setup.body as {
        ceremonyId: string;
        challenge: string;
        rp: PublicKeyCredentialRpEntity;
        user: { id: string; name: string; displayName: string };
        pubKeyCredParams: PublicKeyCredentialParameters[];
        timeout?: number;
        attestation?: AttestationConveyancePreference;
      };
      const cred = (await navigator.credentials.create({
        publicKey: {
          challenge: b64urlToBuf(options.challenge),
          rp: options.rp,
          user: {
            id: b64urlToBuf(options.user.id),
            name: options.user.name,
            displayName: options.user.displayName,
          },
          pubKeyCredParams: options.pubKeyCredParams,
          timeout: options.timeout,
          attestation: options.attestation,
        },
      })) as PublicKeyCredential | null;
      if (!cred) return { ok: false, via: "setup", error: "no credential" };
      const resp = cred.response as AuthenticatorAttestationResponse;
      const finish = await read(
        await fetch("/api/v1/auth/setup", {
          method: "POST",
          credentials: "include",
          headers: headers(),
          body: JSON.stringify({
            bootstrap_token: token,
            ceremonyId: options.ceremonyId,
            display_name: "Owner",
            friendly_name: "E2E passkey",
            attestation: {
              id: cred.id,
              rawId: b64url(cred.rawId),
              type: "public-key",
              response: {
                clientDataJSON: b64url(resp.clientDataJSON),
                attestationObject: b64url(resp.attestationObject),
              },
            },
          }),
        }),
      );
      return finish.ok
        ? { ok: true, via: "setup" }
        : { ok: false, via: "setup", status: finish.status, error: JSON.stringify(finish.body) };
    }

    const opt = await read(
      await fetch("/api/v1/auth/login/options", {
        method: "POST",
        credentials: "include",
        headers: headers(),
        body: "{}",
      }),
    );
    if (!opt.ok) {
      return {
        ok: false,
        via: "login-options",
        status: opt.status,
        error: JSON.stringify({ setup, login: opt.body }),
      };
    }
    const request = opt.body as {
      ceremonyId: string;
      challenge: string;
      rpId?: string;
      timeout?: number;
      userVerification?: UserVerificationRequirement;
      allowCredentials?: Array<{ type: PublicKeyCredentialType; id: string }>;
    };
    const assertion = (await navigator.credentials.get({
      publicKey: {
        challenge: b64urlToBuf(request.challenge),
        rpId: request.rpId,
        timeout: request.timeout,
        userVerification: request.userVerification,
        allowCredentials: request.allowCredentials?.map((cred) => ({
          type: cred.type,
          id: b64urlToBuf(cred.id),
        })),
      },
    })) as PublicKeyCredential | null;
    if (!assertion) return { ok: false, via: "login", error: "no assertion" };
    const a = assertion.response as AuthenticatorAssertionResponse;
    const verify = await read(
      await fetch("/api/v1/auth/login/verify", {
        method: "POST",
        credentials: "include",
        headers: headers(),
        body: JSON.stringify({
          ceremonyId: request.ceremonyId,
          assertion: {
            id: assertion.id,
            rawId: b64url(assertion.rawId),
            type: "public-key",
            response: {
              clientDataJSON: b64url(a.clientDataJSON),
              authenticatorData: b64url(a.authenticatorData),
              signature: b64url(a.signature),
              userHandle: a.userHandle ? b64url(a.userHandle) : null,
            },
          },
        }),
      }),
    );
    return verify.ok
      ? { ok: true, via: "login" }
      : { ok: false, via: "login", status: verify.status, error: JSON.stringify(verify.body) };
    } catch (err) {
      return { ok: false, via: "exception", error: err instanceof Error ? err.message : String(err) };
    }
  }, bootstrapToken);

  if (!result.ok) {
    throw new Error(`owner session failed: ${JSON.stringify(result)}`);
  }
}

export function ensureAuthDir(): void {
  mkdirSync(path.dirname(ownerStatePath), { recursive: true });
}
