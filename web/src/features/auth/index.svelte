<script lang="ts">
	import { onMount, setContext, type Snippet } from 'svelte';
	import AppShell from '#src/components/AppShell.svelte';
	import { Button } from '#src/components/ui/button/index.js';
	import {
		createModelsDevStore,
		MODELS_DEV_KEY
	} from '#src/features/modelsdev/modelsdev.svelte.js';
	import { AUTH_FETCH_KEY, createAuthStore } from './auth.svelte';

	const { children }: { children: Snippet } = $props();

	const auth = createAuthStore();
	setContext(AUTH_FETCH_KEY, auth.authFetch);
	setContext(MODELS_DEV_KEY, createModelsDevStore());

	onMount(() => {
		void auth.init();
	});
</script>

<AppShell email={auth.email} onSignOut={auth.status === 'signedIn' ? auth.signOut : undefined}>
	{#if auth.status === 'loading'}
		<p class="text-sm text-muted-foreground">Loading...</p>
	{:else if auth.status === 'signedIn'}
		{@render children()}
	{:else if auth.status === 'refused'}
		<div class="flex flex-col items-start gap-4">
			<h1>Access denied</h1>
			<p class="max-w-xl text-muted-foreground">
				This account is not the owner of this ai-proxy instance. Sign out and use the owner account.
			</p>
			<Button variant="outline" onclick={() => auth.signOut()}>Sign out</Button>
		</div>
	{:else if auth.status === 'error'}
		<div class="flex flex-col items-start gap-4">
			<h1>Something went wrong</h1>
			<p class="max-w-xl text-muted-foreground">
				Could not verify your session. Reload the page or try again later.
			</p>
		</div>
	{:else}
		<div class="flex flex-col items-start gap-4">
			<h1>ai-proxy admin</h1>
			<p class="max-w-xl text-muted-foreground">
				This is a private admin console. Sign in with the owner account to continue.
			</p>
			<Button onclick={() => void auth.signIn()}>Sign in</Button>
		</div>
	{/if}
</AppShell>
