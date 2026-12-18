<script lang="ts">
	import * as Select from '#src/components/ui/select/index.js';
	import { Button } from '#src/components/ui/button/index.js';
	import { Input } from '#src/components/ui/input/index.js';
	import { Label } from '#src/components/ui/label/index.js';
	import { Switch } from '#src/components/ui/switch/index.js';
	import type { createModelsDevStore } from '#src/features/modelsdev/modelsdev.svelte.js';
	import { DEEPSEEK_THINKING, type ProviderKind, THINKING_LEVELS } from './presets';
	import {
		MODEL_KINDS,
		canBenchmarkModel,
		canTestModel,
		formatBenchmark,
		type ModelKind,
		setThinkingLevel,
		setThinkingParams,
		type createProvidersStore
	} from './providers.svelte';

	interface Props {
		store: ReturnType<typeof createProvidersStore>;
		modelsDev: ReturnType<typeof createModelsDevStore>;
		onsaved: () => void;
	}

	const { store, modelsDev, onsaved }: Props = $props();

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
			if (ok) onsaved();
		});
	}
</script>

<form class="flex flex-col gap-6" onsubmit={submit}>
	<div class="grid gap-6 md:grid-cols-2">
		<div class="flex flex-col gap-4">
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
		</div>
		<div class="flex flex-col gap-2">
			<Label>Models</Label>
			{#each store.draft.models as row (row.key)}
				{@const test = store.tests[row.key]}
				{@const bench = store.benchmarks[row.key]}
				<div class="flex flex-col gap-1">
					<div class="flex flex-wrap items-center gap-2">
						<Input
							class="min-w-40 flex-1 font-mono"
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
						{#if row.kind === 'chat'}
							<Button
								type="button"
								variant="outline"
								size="sm"
								disabled={!canBenchmarkModel(row, store.editingId) || bench?.loading}
								onclick={() => void store.benchmarkModel(row.key)}
							>
								{bench?.loading ? 'Running...' : 'Benchmark'}
							</Button>
						{/if}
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
					<details class="text-sm">
						<summary class="cursor-pointer text-muted-foreground">
							Thinking levels{row.thinking.length
								? `: ${row.thinking.map((l) => l.level).join(', ')}`
								: ' (off, request fields pass through)'}
						</summary>
						<div class="mt-2 flex flex-col gap-2">
							{#each THINKING_LEVELS as level (level)}
								{@const supported = row.thinking.find((l) => l.level === level)}
								<div class="grid grid-cols-[6.5rem_1fr] items-center gap-2">
									<Label class="font-normal">
										<input
											type="checkbox"
											checked={!!supported}
											onchange={(e) =>
												store.updateModel(row.key, {
													thinking: setThinkingLevel(row.thinking, level, e.currentTarget.checked)
												})}
										/>
										{level}
									</Label>
									{#if supported}
										<Input
											class="font-mono"
											aria-label="Params for {level}"
											placeholder={'JSON object merged into the request, e.g. {"reasoning_effort":"high"}'}
											value={supported.params}
											oninput={(e) =>
												store.updateModel(row.key, {
													thinking: setThinkingParams(row.thinking, level, e.currentTarget.value)
												})}
										/>
									{/if}
								</div>
							{/each}
							<Button
								type="button"
								variant="outline"
								size="sm"
								class="self-start"
								onclick={() => store.updateModel(row.key, { thinking: DEEPSEEK_THINKING })}
							>
								DeepSeek preset
							</Button>
						</div>
					</details>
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
					{#if bench?.result}
						<p
							class="rounded-md border px-3 py-2 font-mono text-xs break-all {bench.result.ok
								? 'border-success/40 bg-success/10 text-success'
								: 'border-destructive/40 bg-destructive/10 text-destructive'}"
						>
							{bench.result.ok ? formatBenchmark(bench.result) : bench.result.snippet}
						</p>
					{:else if bench?.error}
						<p class="text-sm text-destructive">{bench.error}</p>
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
				Test sends one real, metered request using the first enabled key. Benchmark streams 5
				seconds of output from the first token (metered) to measure token speed; chat models only.
				{#if !store.editingId}Save the provider first: both use its saved settings.{/if}
			</p>
		</div>
	</div>
	{#if store.error}
		<p class="text-sm text-destructive">{store.error}</p>
	{/if}
	<div>
		<Button type="submit">{store.editingId ? 'Save' : 'Add'}</Button>
	</div>
</form>
