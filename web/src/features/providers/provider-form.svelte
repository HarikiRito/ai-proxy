<script lang="ts">
	import * as Dialog from '#src/components/ui/dialog/index.js';
	import * as Select from '#src/components/ui/select/index.js';
	import { Button } from '#src/components/ui/button/index.js';
	import { Input } from '#src/components/ui/input/index.js';
	import { Label } from '#src/components/ui/label/index.js';
	import { Switch } from '#src/components/ui/switch/index.js';
	import type { createModelsDevStore } from '#src/features/modelsdev/modelsdev.svelte.js';
	import type { ProviderKind } from './presets';
	import {
		MODEL_KINDS,
		canTestModel,
		type ModelKind,
		type createProvidersStore
	} from './providers.svelte';

	interface Props {
		store: ReturnType<typeof createProvidersStore>;
		modelsDev: ReturnType<typeof createModelsDevStore>;
		open?: boolean;
	}

	let { store, modelsDev, open = $bindable(false) }: Props = $props();

	const KINDS: { value: ProviderKind; label: string }[] = [
		{ value: 'openai_compatible', label: 'OpenAI compatible' },
		{ value: 'anthropic', label: 'Anthropic' }
	];

	const presetLabel = $derived(
		modelsDev.presets.find((p) => p.id === store.draft.presetId)?.name ?? 'Custom'
	);
	const kindLabel = $derived(KINDS.find((k) => k.value === store.draft.kind)?.label);

	const modelKindLabel = (kind: ModelKind) => MODEL_KINDS.find((k) => k.value === kind)?.label;

	function submit(event: SubmitEvent) {
		event.preventDefault();
		void store.submitDraft().then((ok) => {
			if (ok) open = false;
		});
	}
</script>

<Dialog.Root bind:open onOpenChange={(o) => !o && store.resetDraft()}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>{store.editingId ? 'Edit provider' : 'Add provider'}</Dialog.Title>
			<Dialog.Description>Pick a preset or enter any compatible address.</Dialog.Description>
		</Dialog.Header>
		<form class="flex flex-col gap-4" onsubmit={submit}>
			{#if !store.editingId}
				<div class="flex flex-col gap-2">
					<Label>Preset</Label>
					<Select.Root
						type="single"
						value={store.draft.presetId}
						onValueChange={(v) => store.applyPreset(modelsDev.presets.find((p) => p.id === v))}
					>
						<Select.Trigger class="w-full">{presetLabel}</Select.Trigger>
						<Select.Content>
							<Select.Item value="custom" label="Custom">Custom</Select.Item>
							{#each modelsDev.presets as preset (preset.id)}
								<Select.Item value={preset.id} label={preset.name}>{preset.name}</Select.Item>
							{/each}
						</Select.Content>
					</Select.Root>
					{#if modelsDev.status === 'error'}
						<p class="text-sm text-muted-foreground">Could not load presets from models.dev.</p>
					{/if}
				</div>
			{/if}
			<div class="flex flex-col gap-2">
				<Label for="provider-name">Name</Label>
				<Input
					id="provider-name"
					value={store.draft.name}
					oninput={(e) => store.updateDraft({ name: e.currentTarget.value })}
				/>
			</div>
			<div class="flex flex-col gap-2">
				<Label>Kind</Label>
				<Select.Root
					type="single"
					value={store.draft.kind}
					onValueChange={(v) => store.updateDraft({ kind: v as ProviderKind })}
				>
					<Select.Trigger class="w-full">{kindLabel}</Select.Trigger>
					<Select.Content>
						{#each KINDS as kind (kind.value)}
							<Select.Item value={kind.value} label={kind.label}>{kind.label}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>
			<div class="flex flex-col gap-2">
				<Label for="provider-url">Base URL</Label>
				<Input
					id="provider-url"
					value={store.draft.baseUrl}
					oninput={(e) => store.updateDraft({ baseUrl: e.currentTarget.value, presetId: 'custom' })}
				/>
			</div>
			<div class="flex flex-col gap-2">
				<Label>Endpoint paths</Label>
				{#each MODEL_KINDS as k (k.value)}
					<div class="grid grid-cols-[6.5rem_1fr] items-center gap-2">
						<Label for="provider-path-{k.value}" class="font-normal">{k.label}</Label>
						<Input
							id="provider-path-{k.value}"
							class="font-mono"
							placeholder={k.defaultPath}
							value={store.draft.paths[k.value]}
							oninput={(e) =>
								store.updateDraft({
									paths: { ...store.draft.paths, [k.value]: e.currentTarget.value }
								})}
						/>
					</div>
				{/each}
				<p class="text-sm text-muted-foreground">Appended to base URL. Empty = default.</p>
			</div>
			<div class="flex flex-col gap-2">
				<Label>Models</Label>
				{#each store.draft.models as row (row.key)}
					{@const test = store.tests[row.key]}
					<div class="flex flex-col gap-1">
						<div class="flex items-center gap-2">
							<Input
								class="min-w-0 flex-1 font-mono"
								aria-label="Model id"
								value={row.id}
								oninput={(e) => store.updateModel(row.key, { id: e.currentTarget.value })}
							/>
							<Select.Root
								type="single"
								value={row.kind}
								onValueChange={(v) => store.updateModel(row.key, { kind: v as ModelKind })}
							>
								<Select.Trigger class="w-36" aria-label="Model kind">
									{modelKindLabel(row.kind)}
								</Select.Trigger>
								<Select.Content>
									{#each MODEL_KINDS as k (k.value)}
										<Select.Item value={k.value} label={k.label}>{k.label}</Select.Item>
									{/each}
								</Select.Content>
							</Select.Root>
							<span title={row.kind === 'transcription' ? 'Needs audio' : undefined}>
								<Button
									type="button"
									variant="outline"
									size="sm"
									disabled={!canTestModel(row, store.editingId) || test?.loading}
									onclick={() => void store.testModel(row.key)}
								>
									{test?.loading ? 'Testing...' : 'Test'}
								</Button>
							</span>
							<Button
								type="button"
								variant="ghost"
								size="sm"
								aria-label="Remove model"
								onclick={() => store.removeModel(row.key)}
							>
								&times;
							</Button>
						</div>
						{#if test?.result}
							<p
								class="rounded-md border px-3 py-2 font-mono text-xs break-all {test.result.ok
									? 'border-success/40 bg-success/10 text-success'
									: 'border-destructive/40 bg-destructive/10 text-destructive'}"
							>
								{test.result.status}
								{test.result.statusText} - {test.result.latencyMs} ms - POST {test.result.url}
								<span class="mt-1 block whitespace-pre-wrap">{test.result.snippet}</span>
							</p>
						{:else if test?.error}
							<p class="text-sm text-destructive">{test.error}</p>
						{/if}
					</div>
				{/each}
				<Button
					type="button"
					variant="link"
					size="sm"
					class="self-start px-0"
					onclick={() => store.addModel()}
				>
					+ Add model
				</Button>
				<p class="text-sm text-muted-foreground">
					Test sends one real, metered request using the first enabled key.
				</p>
			</div>
			<div class="flex flex-col gap-2">
				<Label for="provider-affinity">Cache affinity (seconds)</Label>
				<Input
					id="provider-affinity"
					type="number"
					min="0"
					value={store.draft.cacheAffinitySeconds}
					oninput={(e) =>
						store.updateDraft({ cacheAffinitySeconds: e.currentTarget.valueAsNumber || 0 })}
				/>
			</div>
			<div class="flex flex-col gap-2">
				<Label for="provider-in-flight">Max in flight (0 = unlimited)</Label>
				<Input
					id="provider-in-flight"
					type="number"
					min="0"
					value={store.draft.maxInFlight}
					oninput={(e) => store.updateDraft({ maxInFlight: e.currentTarget.valueAsNumber || 0 })}
				/>
			</div>
			<div class="flex items-center gap-2">
				<Switch
					checked={store.draft.enabled}
					onCheckedChange={(enabled) => store.updateDraft({ enabled })}
				/>
				<Label>Enabled</Label>
			</div>
			{#if store.error}
				<p class="text-sm text-destructive">{store.error}</p>
			{/if}
			<Dialog.Footer>
				<Button type="submit">{store.editingId ? 'Save' : 'Add'}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
