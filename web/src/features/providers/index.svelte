<script lang="ts">
	import { getContext, onMount } from 'svelte';
	import { Badge } from '#src/components/ui/badge/index.js';
	import { Button } from '#src/components/ui/button/index.js';
	import * as Table from '#src/components/ui/table/index.js';
	import EmptyState from '#src/components/EmptyState.svelte';
	import PageHeader from '#src/components/PageHeader.svelte';
	import { AUTH_FETCH_KEY } from '#src/features/auth/auth.svelte.js';
	import {
		MODELS_DEV_KEY,
		type createModelsDevStore
	} from '#src/features/modelsdev/modelsdev.svelte.js';
	import KeyForm from './key-form.svelte';
	import ProviderForm from './provider-form.svelte';
	import {
		createProvidersStore,
		opencodeKeysNote,
		type AuthFetch,
		type Provider,
		type ProviderKey
	} from './providers.svelte';

	const store = createProvidersStore(getContext<AuthFetch>(AUTH_FETCH_KEY));

	const modelsDev = getContext<ReturnType<typeof createModelsDevStore>>(MODELS_DEV_KEY);

	let formOpen = $state(false);
	let keyTarget = $state<{ provider: Provider; key: ProviderKey | null } | null>(null);

	onMount(() => {
		void store.load();
		void modelsDev.load();
	});

	function openCreate() {
		store.resetDraft();
		formOpen = true;
	}

	function openEdit(provider: Provider) {
		store.startEdit(provider);
		formOpen = true;
	}

	function openKeyForm(provider: Provider, key: ProviderKey | null) {
		store.clearError();
		keyTarget = { provider, key };
	}

	function remove(message: string, run: () => Promise<boolean>) {
		if (confirm(message)) void run();
	}
</script>

<div class="flex flex-col gap-6">
	<PageHeader title="Providers" description="Upstream APIs and the keys used to call them.">
		{#snippet actions()}
			<Button onclick={openCreate}>Add provider</Button>
		{/snippet}
	</PageHeader>

	{#if store.error && !formOpen && !keyTarget}
		<p class="text-sm text-destructive-foreground" data-testid="providers-error">{store.error}</p>
	{/if}

	{#if store.providers.length}
		<Table.Root>
			<Table.Header>
				<Table.Row>
					<Table.Head>Name</Table.Head>
					<Table.Head class="hidden md:table-cell">Type</Table.Head>
					<Table.Head class="hidden md:table-cell">Base URL</Table.Head>
					<Table.Head class="hidden text-right md:table-cell">Models</Table.Head>
					<Table.Head>Status</Table.Head>
					<Table.Head></Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each store.providers as provider (provider.id)}
					<Table.Row class="border-b-0">
						<Table.Cell class="font-semibold">{provider.name}</Table.Cell>
						<Table.Cell class="hidden md:table-cell">{provider.kind}</Table.Cell>
						<Table.Cell class="hidden max-w-64 truncate md:table-cell">
							<code class="text-xs text-muted-foreground" title={provider.baseUrl}
								>{provider.baseUrl}</code
							>
						</Table.Cell>
						<Table.Cell class="hidden text-right md:table-cell">{provider.models.length}</Table.Cell
						>
						<Table.Cell>
							<Badge variant={provider.enabled ? 'default' : 'secondary'}>
								{provider.enabled ? 'active' : 'disabled'}
							</Badge>
						</Table.Cell>
						<Table.Cell class="text-right whitespace-normal">
							<div class="flex flex-wrap justify-end">
								<Button variant="ghost" size="sm" onclick={() => openKeyForm(provider, null)}>
									Add key
								</Button>
								<Button variant="ghost" size="sm" onclick={() => openEdit(provider)}>Edit</Button>
								<Button
									variant="destructive"
									size="sm"
									onclick={() =>
										remove(`Delete provider ${provider.name} and its keys?`, () =>
											store.deleteProvider(provider.id)
										)}
								>
									Delete
								</Button>
							</div>
						</Table.Cell>
					</Table.Row>
					<Table.Row class="hover:bg-transparent">
						<Table.Cell colspan={6} class="h-auto pt-0 pb-3 whitespace-normal">
							<div class="flex flex-col gap-2 text-xs text-muted-foreground">
								<span>
									affinity {provider.cacheAffinitySeconds}s · capacity {provider.capacity}{provider.maxInFlight
										? ` (cap ${provider.maxInFlight})`
										: ''}
								</span>
								{#if opencodeKeysNote(provider.baseUrl, provider.keys.length)}
									<Badge
										variant="outline"
										class="h-auto whitespace-normal"
										data-testid="opencode-keys-note"
										>{opencodeKeysNote(provider.baseUrl, provider.keys.length)}</Badge
									>
								{/if}
								{#each provider.keys as key (key.id)}
									<div
										class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-md border bg-muted px-3 py-2 text-sm text-foreground"
									>
										<span class="font-medium">{key.name}</span>
										<code class="text-xs break-all text-muted-foreground">{key.maskedKey}</code>
										<span class="text-muted-foreground">max {key.maxInFlight}</span>
										<span class="text-muted-foreground">weight {key.weight}</span>
										<Badge variant={key.enabled ? 'default' : 'secondary'}>
											{key.enabled ? 'active' : 'disabled'}
										</Badge>
										<span class="ml-auto"></span>
										<Button variant="ghost" size="xs" onclick={() => openKeyForm(provider, key)}>
											Edit
										</Button>
										<Button
											variant="ghost"
											size="xs"
											onclick={() => void store.updateKey(key.id, { enabled: !key.enabled })}
										>
											{key.enabled ? 'Disable' : 'Enable'}
										</Button>
										<Button
											variant="destructive"
											size="xs"
											onclick={() =>
												remove(`Delete key ${key.name}?`, () => store.deleteKey(key.id))}
										>
											Delete
										</Button>
									</div>
								{:else}
									<span>No keys yet.</span>
								{/each}
							</div>
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	{:else if !store.loading}
		<EmptyState message="No providers. Add one to route requests.">
			<Button onclick={openCreate}>Add provider</Button>
		</EmptyState>
	{/if}
</div>

<ProviderForm {store} {modelsDev} bind:open={formOpen} />
<KeyForm {store} target={keyTarget} onclose={() => (keyTarget = null)} />
