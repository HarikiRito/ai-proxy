<script lang="ts">
	import { getContext, onMount } from 'svelte';
	import { Badge } from '#src/components/ui/badge/index.js';
	import { Button } from '#src/components/ui/button/index.js';
	import EmptyState from '#src/components/EmptyState.svelte';
	import PageHeader from '#src/components/PageHeader.svelte';
	import { Switch } from '#src/components/ui/switch/index.js';
	import { toast } from 'svelte-sonner';
	import { cn } from '#src/utils.js';
	import * as Card from '#src/components/ui/card/index.js';
	import { AUTH_FETCH_KEY } from '#src/features/auth/auth.svelte.js';
	import ModelForm from './model-form.svelte';
	import {
		affinityWarning,
		createVirtualModelsStore,
		KIND_LABELS,
		STATUS_REASONS,
		STRATEGY_LABELS,
		type AuthFetch,
		type VirtualModel
	} from './virtualmodels.svelte';

	const store = createVirtualModelsStore(getContext<AuthFetch>(AUTH_FETCH_KEY));

	let formOpen = $state(false);

	onMount(() => {
		void store.load();
	});

	function openCreate() {
		store.startCreate();
		formOpen = true;
	}

	function openEdit(model: VirtualModel) {
		store.startEdit(model);
		formOpen = true;
	}

	async function toggleTier(model: VirtualModel, priority: number, enabled: boolean) {
		if (store.isTierPending(model.id, priority)) return;
		const failure = await store.setTierEnabled(model.id, priority, enabled);
		if (failure) toast.error(failure);
	}

	function remove(model: VirtualModel) {
		if (confirm(`Delete virtual model ${model.name}?`)) void store.remove(model.id);
	}
</script>

<div class="flex flex-col gap-6">
	<PageHeader title="Virtual models" description="Map one name to one or more provider models.">
		{#snippet actions()}
			<Button onclick={openCreate}>New virtual model</Button>
		{/snippet}
	</PageHeader>

	{#if store.error && !formOpen}
		<p class="text-sm text-destructive" data-testid="virtualmodels-error">{store.error}</p>
	{/if}

	<div class="flex flex-col gap-3">
		{#each store.models as model (model.id)}
			<Card.Root>
				<Card.Header>
					<Card.Title class="flex flex-wrap items-center gap-2">
						<code class="font-semibold">{model.name}</code>
						<Badge variant="outline">{KIND_LABELS[model.kind]}</Badge>
						<span class="ml-auto flex gap-1">
							<Button variant="ghost" size="sm" onclick={() => openEdit(model)}>Edit</Button>
							<Button variant="destructive" size="sm" onclick={() => remove(model)}>Delete</Button>
						</span>
					</Card.Title>
					<Card.Description>
						{STRATEGY_LABELS[model.strategy]} | cache affinity {model.cacheAffinity ? 'on' : 'off'}
					</Card.Description>
				</Card.Header>
				<Card.Content>
					{@const warning = affinityWarning(
						model.cacheAffinity,
						model.tiers.flatMap((t) => t.entries.map((e) => e.providerId)),
						store.providers
					)}
					{#if warning}
						<p class="rounded-md border bg-muted px-3 py-2 text-xs text-muted-foreground">
							{warning}
						</p>
					{/if}
					{#each model.tiers as tier (tier.priority)}
						<div class="flex items-start gap-3 rounded-md border p-3">
							<div class="flex min-w-0 flex-1 flex-col gap-2">
								<span class="flex items-center gap-2 text-xs font-medium text-muted-foreground">
									Tier {tier.priority + 1}
									{#if !tier.enabled}
										<Badge variant="outline">Disabled</Badge>
									{/if}
								</span>
								{#each tier.entries as entry (entry.id)}
									<div
										class={cn(
											'flex flex-wrap items-center gap-x-2 gap-y-1',
											!tier.enabled && 'opacity-50'
										)}
									>
										<Badge variant="outline" class="h-auto font-mono break-words whitespace-normal">
											{entry.providerName || 'Unknown provider'}/{entry.model}
										</Badge>
										<span class="text-xs text-muted-foreground">weight {entry.weight}</span>
										{#if entry.dropParams.length}
											<Badge variant="secondary" class="h-auto break-words whitespace-normal">
												drops {entry.dropParams.join(', ')}
											</Badge>
										{/if}
										{#if entry.status !== 'ok'}
											<Badge variant="destructive" title={STATUS_REASONS[entry.status]}>
												{STATUS_REASONS[entry.status]}
											</Badge>
										{/if}
									</div>
								{/each}
							</div>
							<Switch
								checked={tier.enabled}
								disabled={store.isTierPending(model.id, tier.priority)}
								aria-label="Tier {tier.priority + 1} enabled"
								onCheckedChange={(enabled) => void toggleTier(model, tier.priority, enabled)}
							/>
						</div>
					{/each}
				</Card.Content>
			</Card.Root>
		{:else}
			{#if !store.loading}
				<EmptyState message="No virtual models. Map one name to one or more provider models.">
					<Button onclick={openCreate}>New virtual model</Button>
				</EmptyState>
			{/if}
		{/each}
	</div>
</div>

<ModelForm {store} bind:open={formOpen} />
