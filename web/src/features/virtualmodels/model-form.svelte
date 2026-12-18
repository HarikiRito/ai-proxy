<script lang="ts">
	import { Badge } from '#src/components/ui/badge/index.js';
	import { Button } from '#src/components/ui/button/index.js';
	import * as Dialog from '#src/components/ui/dialog/index.js';
	import { Input } from '#src/components/ui/input/index.js';
	import { Label } from '#src/components/ui/label/index.js';
	import * as Select from '#src/components/ui/select/index.js';
	import { Switch } from '#src/components/ui/switch/index.js';
	import { THINKING_LEVELS } from '#src/features/providers/presets.js';
	import {
		affinityWarning,
		KIND_LABELS,
		KINDS,
		modelSuggestions,
		STRATEGIES,
		STRATEGY_LABELS,
		type createVirtualModelsStore,
		type Kind,
		type Strategy
	} from './virtualmodels.svelte';

	interface Props {
		store: ReturnType<typeof createVirtualModelsStore>;
		open?: boolean;
	}

	const FOLLOW_CLIENT = 'client';

	let { store, open = $bindable(false) }: Props = $props();

	const warning = $derived(
		affinityWarning(
			store.draft.cacheAffinity,
			store.draft.tiers.flatMap((t) => t.entries.map((e) => e.providerId)),
			store.providers
		)
	);

	function submit(event: SubmitEvent) {
		event.preventDefault();
		void store.submit().then((ok) => {
			if (ok) open = false;
		});
	}
</script>

<Dialog.Root bind:open onOpenChange={(o) => !o && store.resetDraft()}>
	<Dialog.Content class="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
		<Dialog.Header>
			<Dialog.Title>{store.editingId ? 'Edit virtual model' : 'New virtual model'}</Dialog.Title>
			<Dialog.Description>
				Tiers are tried in order; entries inside a tier share load by the chosen strategy.
			</Dialog.Description>
		</Dialog.Header>
		<form class="flex flex-col gap-4" onsubmit={submit}>
			<div class="flex flex-col gap-2">
				<Label for="vm-name">Name</Label>
				<Input
					id="vm-name"
					value={store.draft.name}
					readonly={store.editingId !== null}
					oninput={(e) => store.updateDraft({ name: e.currentTarget.value })}
				/>
			</div>
			<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
				<div class="flex flex-col gap-2">
					<Label>Kind</Label>
					<Select.Root
						type="single"
						value={store.draft.kind}
						onValueChange={(v) => store.updateDraft({ kind: v as Kind })}
					>
						<Select.Trigger class="w-full">{KIND_LABELS[store.draft.kind]}</Select.Trigger>
						<Select.Content>
							{#each KINDS as kind (kind)}
								<Select.Item value={kind} label={KIND_LABELS[kind]}>{KIND_LABELS[kind]}</Select.Item
								>
							{/each}
						</Select.Content>
					</Select.Root>
				</div>
				<div class="flex flex-col gap-2">
					<Label>Strategy</Label>
					<Select.Root
						type="single"
						value={store.draft.strategy}
						onValueChange={(v) => store.updateDraft({ strategy: v as Strategy })}
					>
						<Select.Trigger class="w-full">{STRATEGY_LABELS[store.draft.strategy]}</Select.Trigger>
						<Select.Content>
							{#each STRATEGIES as strategy (strategy)}
								<Select.Item value={strategy} label={STRATEGY_LABELS[strategy]}>
									{STRATEGY_LABELS[strategy]}
								</Select.Item>
							{/each}
						</Select.Content>
					</Select.Root>
				</div>
			</div>
			<div class="flex flex-col gap-2">
				<Label>Thinking</Label>
				<Select.Root
					type="single"
					value={store.draft.thinking || FOLLOW_CLIENT}
					onValueChange={(v) => store.updateDraft({ thinking: v === FOLLOW_CLIENT ? '' : v })}
				>
					<Select.Trigger class="w-full sm:w-64">
						{store.draft.thinking || 'Follow client'}
					</Select.Trigger>
					<Select.Content>
						<Select.Item value={FOLLOW_CLIENT} label="Follow client">Follow client</Select.Item>
						{#each THINKING_LEVELS as level (level)}
							<Select.Item value={level} label={level}>{level}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
				<p class="text-sm text-muted-foreground">
					A level overrides the client's reasoning fields, mapped per target model.
				</p>
			</div>
			<div class="flex items-center gap-2">
				<Switch
					checked={store.draft.cacheAffinity}
					onCheckedChange={(cacheAffinity) => store.updateDraft({ cacheAffinity })}
				/>
				<Label>Cache affinity</Label>
			</div>
			{#if warning}
				<p class="rounded-md border bg-muted px-3 py-2 text-xs text-muted-foreground">{warning}</p>
			{/if}

			{#each store.draft.tiers as tier, ti (ti)}
				<div class="flex flex-col gap-3 rounded-lg border p-3">
					<div class="flex flex-wrap items-center gap-x-2 gap-y-2">
						<span class="text-sm font-semibold">Tier {ti + 1}</span>
						<Switch
							checked={tier.enabled}
							aria-label="Tier {ti + 1} enabled"
							onCheckedChange={(enabled) => store.setDraftTierEnabled(ti, enabled)}
						/>
						{#if !tier.enabled}
							<Badge variant="outline">Disabled</Badge>
						{/if}
						<div class="flex w-full justify-end gap-1 sm:ml-auto sm:w-auto">
							<Button
								type="button"
								variant="ghost"
								size="sm"
								disabled={ti === 0}
								onclick={() => store.moveTier(ti, 'up')}>Up</Button
							>
							<Button
								type="button"
								variant="ghost"
								size="sm"
								disabled={ti === store.draft.tiers.length - 1}
								onclick={() => store.moveTier(ti, 'down')}>Down</Button
							>
							<Button
								type="button"
								variant="destructive"
								size="sm"
								disabled={store.draft.tiers.length === 1}
								onclick={() => store.removeTier(ti)}>Remove</Button
							>
						</div>
					</div>
					{#each tier.entries as entry, ei (ei)}
						<div class="flex flex-wrap items-center gap-2 rounded-md border bg-muted/40 p-2 sm:p-3">
							<Select.Root
								type="single"
								value={entry.providerId}
								onValueChange={(v) => store.updateEntry(ti, ei, { providerId: v })}
							>
								<Select.Trigger class="w-full sm:w-44">
									{store.providerLabel(entry.providerId)}
								</Select.Trigger>
								<Select.Content>
									{#each store.providerOptions as provider (provider.id)}
										<Select.Item value={provider.id} label={provider.name}>
											{provider.name}
										</Select.Item>
									{/each}
								</Select.Content>
							</Select.Root>
							<Input
								class="min-w-40 flex-1"
								placeholder="Upstream model"
								aria-label="Upstream model"
								list="models-{ti}-{ei}"
								value={entry.model}
								oninput={(e) => store.updateEntry(ti, ei, { model: e.currentTarget.value })}
							/>
							<datalist id="models-{ti}-{ei}">
								{#each modelSuggestions(store.providers, entry.providerId) as id (id)}
									<option value={id}></option>
								{/each}
							</datalist>
							<Input
								class="w-20"
								type="number"
								min="1"
								aria-label="Weight"
								value={entry.weight}
								oninput={(e) =>
									store.updateEntry(ti, ei, { weight: e.currentTarget.valueAsNumber || 0 })}
							/>
							<Button
								type="button"
								variant="outline"
								size="sm"
								disabled={tier.entries.length === 1}
								onclick={() => store.removeEntry(ti, ei)}>Remove</Button
							>
							<Input
								class="w-full"
								placeholder="Drop params, comma separated (e.g. chat_template_kwargs)"
								aria-label="Drop params"
								value={entry.dropParams}
								oninput={(e) => store.updateEntry(ti, ei, { dropParams: e.currentTarget.value })}
							/>
						</div>
					{/each}
					<Button
						type="button"
						variant="outline"
						size="sm"
						class="self-start"
						onclick={() => store.addEntry(ti)}>Add entry</Button
					>
				</div>
			{/each}
			<Button type="button" variant="outline" class="self-start" onclick={store.addTier}>
				Add tier
			</Button>

			{#if store.error}
				<p class="text-sm text-destructive">{store.error}</p>
			{/if}
			<Dialog.Footer>
				<Button type="submit">{store.editingId ? 'Save' : 'Add'}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
