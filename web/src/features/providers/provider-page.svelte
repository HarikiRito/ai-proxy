<script lang="ts">
	import { getContext, onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import PageHeader from '#src/components/PageHeader.svelte';
	import { AUTH_FETCH_KEY } from '#src/features/auth/auth.svelte.js';
	import {
		MODELS_DEV_KEY,
		type createModelsDevStore
	} from '#src/features/modelsdev/modelsdev.svelte.js';
	import ProviderFields from './provider-fields.svelte';
	import { createProvidersStore, type AuthFetch } from './providers.svelte';

	// No id = add a provider.
	const { id }: { id?: string } = $props();

	const store = createProvidersStore(getContext<AuthFetch>(AUTH_FETCH_KEY));
	const modelsDev = getContext<ReturnType<typeof createModelsDevStore>>(MODELS_DEV_KEY);

	let status = $state<'loading' | 'ready' | 'missing'>('loading');

	onMount(async () => {
		void modelsDev.load();
		if (!id) {
			store.resetDraft();
			status = 'ready';
			return;
		}
		await store.load();
		const provider = store.providers.find((p) => p.id === id);
		if (provider) store.startEdit(provider);
		status = provider ? 'ready' : 'missing';
	});
</script>

<div class="flex flex-col gap-6">
	<a href="/providers" class="text-sm text-muted-foreground hover:underline">&larr; Providers</a>
	<PageHeader
		title={id ? 'Edit provider' : 'Add provider'}
		description="Pick a preset or enter any compatible address."
	/>
	{#if status === 'ready'}
		<ProviderFields {store} {modelsDev} onsaved={() => void goto('/providers')} />
	{:else if status === 'missing'}
		<p class="text-sm text-destructive-foreground">{store.error || 'Provider not found.'}</p>
	{/if}
</div>
