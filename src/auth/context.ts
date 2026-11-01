import { inject, type InjectionKey } from 'vue';
import type { AuthClient } from './client.ts';
export const authKey: InjectionKey<AuthClient> = Symbol('account-session');
export function useAuth() {
  const auth = inject(authKey);
  if (!auth) throw new Error('Account session context is missing');
  return auth;
}
