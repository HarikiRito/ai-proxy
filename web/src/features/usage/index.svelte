<script lang="ts">
	import { getContext, onMount } from 'svelte';
	import { Badge } from '#src/components/ui/badge/index.js';
	import { Button } from '#src/components/ui/button/index.js';
	import PageHeader from '#src/components/PageHeader.svelte';
	import StatTile from '#src/components/StatTile.svelte';
	import { cn, formatTime, formatTokens } from '#src/utils.js';
	import * as Select from '#src/components/ui/select/index.js';
	import * as Table from '#src/components/ui/table/index.js';
	import { AUTH_FETCH_KEY } from '#src/features/auth/auth.svelte.js';
	import {
		createUsageStore,
		GROUP_LABELS,
		GROUPS,
		hitRatio,
		keyState,
		overall,
		PAGE_SIZE,
		statusVariant,
		type AuthFetch
	} from './usage.svelte';

	const store = createUsageStore(getContext<AuthFetch>(AUTH_FETCH_KEY));

	onMount(() => {
		void store.load();
		store.startLive();
		return store.stopLive;
	});

	const ALL = 'all';
	const proxyKeyLabel = $derived(
		store.proxyKeys.keys.find((k) => k.id === store.filter.proxyKeyId)?.name ?? 'All keys'
	);
	const summary = $derived(overall(store.totals));
	const sum = (pick: (t: (typeof store.totals)[number]) => number) =>
		store.totals.reduce((n, t) => n + pick(t), 0);
	const from = $derived(store.page * PAGE_SIZE + 1);
	const to = $derived(Math.min((store.page + 1) * PAGE_SIZE, store.total));
	const affinityVariant = { hit: 'default', break: 'destructive', new: 'secondary' } as const;
</script>

<div class="flex flex-col gap-6">
	<PageHeader title="Usage" description="Traffic, cache behaviour and live provider key status.">
		{#snippet actions()}
			<div class="flex flex-wrap items-center gap-2">
				<Select.Root
					type="single"
					value={store.filter.proxyKeyId || ALL}
					onValueChange={(v) => void store.setFilter({ proxyKeyId: v === ALL ? '' : v })}
				>
					<Select.Trigger class="w-40" aria-label="Proxy key">{proxyKeyLabel}</Select.Trigger>
					<Select.Content>
						<Select.Item value={ALL} label="All keys">All keys</Select.Item>
						{#each store.proxyKeys.keys as key (key.id)}
							<Select.Item value={key.id} label={key.name}>{key.name}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
				<Select.Root
					type="single"
					value={store.filter.virtualModel || ALL}
					onValueChange={(v) => void store.setFilter({ virtualModel: v === ALL ? '' : v })}
				>
					<Select.Trigger class="w-44" aria-label="Virtual model"
						>{store.filter.virtualModel || 'All models'}</Select.Trigger
					>
					<Select.Content>
						<Select.Item value={ALL} label="All models">All models</Select.Item>
						{#each store.virtualModels.models as model (model.id)}
							<Select.Item value={model.name} label={model.name}>{model.name}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>
		{/snippet}
	</PageHeader>

	<div class="grid grid-cols-2 gap-4 lg:grid-cols-5">
		<StatTile label="Requests" value={sum((t) => t.requests)} />
		<StatTile label="Tokens in" value={formatTokens(sum((t) => t.inputTokens))} />
		<StatTile label="Tokens out" value={formatTokens(sum((t) => t.outputTokens))} />
		<StatTile label="Errors" value={sum((t) => t.errors)} />
		<StatTile label="Cache hit ratio" value={summary.ratio} />
	</div>

	<section class="flex flex-col gap-3" data-testid="usage-live">
		<h2>Live status</h2>
		{#if store.errors.live}
			<p class="text-sm text-destructive">{store.errors.live}</p>
		{/if}
		<Table.Root>
			<Table.Header>
				<Table.Row>
					<Table.Head class="px-2 sm:px-4">Provider</Table.Head>
					<Table.Head class="px-2 sm:px-4">Key</Table.Head>
					<Table.Head class="px-2 sm:px-4">State</Table.Head>
					<Table.Head class="px-2 text-right whitespace-normal sm:px-4 sm:whitespace-nowrap"
						>In flight / max</Table.Head
					>
					<Table.Head class="hidden text-right sm:table-cell">Free slots</Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each store.live as key (key.keyId)}
					{@const state = keyState(key)}
					<Table.Row>
						<Table.Cell class="px-2 font-semibold sm:px-4">{key.providerName}</Table.Cell>
						<Table.Cell class="px-2 sm:px-4">{key.keyName}</Table.Cell>
						<Table.Cell class="px-2 sm:px-4"
							><Badge variant={state.variant}>{state.label}</Badge></Table.Cell
						>
						<Table.Cell class="px-2 text-right sm:px-4"
							>{key.inFlight} / {key.maxInFlight}</Table.Cell
						>
						<Table.Cell class="hidden text-right sm:table-cell">{key.free}</Table.Cell>
					</Table.Row>
				{:else}
					{#if !store.loading.live}
						<Table.Row>
							<Table.Cell colspan={5} class="py-12 text-center text-muted-foreground"
								>No provider keys yet.</Table.Cell
							>
						</Table.Row>
					{/if}
				{/each}
			</Table.Body>
		</Table.Root>
	</section>

	<section class="flex flex-col gap-3" data-testid="usage-totals">
		<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
			<h2>Totals</h2>
			<div class="flex overflow-hidden rounded-md border">
				{#each GROUPS as group (group)}
					<button
						type="button"
						class={cn(
							'h-8 px-3 text-sm font-medium transition-colors',
							store.groupBy === group
								? 'bg-muted text-foreground'
								: 'text-muted-foreground hover:text-foreground'
						)}
						aria-pressed={store.groupBy === group}
						onclick={() => void store.setGroupBy(group)}>{GROUP_LABELS[group]}</button
					>
				{/each}
			</div>
		</div>
		{#if store.errors.totals}
			<p class="text-sm text-destructive">{store.errors.totals}</p>
		{/if}
		<p class="text-sm text-muted-foreground" data-testid="usage-summary">
			Cache hit ratio <span class="font-medium text-foreground">{summary.ratio}</span>
			· Affinity breaks <span class="font-medium text-foreground">{summary.breaks}</span>
		</p>
		<Table.Root>
			<Table.Header>
				<Table.Row>
					<Table.Head>{GROUP_LABELS[store.groupBy]}</Table.Head>
					<Table.Head class="text-right">Requests</Table.Head>
					<Table.Head class="text-right">Errors</Table.Head>
					<Table.Head class="text-right">Input tokens</Table.Head>
					<Table.Head class="text-right">Output tokens</Table.Head>
					<Table.Head class="text-right">Cache read</Table.Head>
					<Table.Head class="text-right">Cache creation</Table.Head>
					<Table.Head class="text-right">Hit ratio</Table.Head>
					<Table.Head class="text-right">Breaks</Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each store.totals as row (row.label)}
					<Table.Row>
						<Table.Cell class="font-semibold">{row.label}</Table.Cell>
						<Table.Cell class="text-right">{row.requests}</Table.Cell>
						<Table.Cell class="text-right">{row.errors}</Table.Cell>
						<Table.Cell class="text-right">{formatTokens(row.inputTokens)}</Table.Cell>
						<Table.Cell class="text-right">{formatTokens(row.outputTokens)}</Table.Cell>
						<Table.Cell class="text-right">{formatTokens(row.cacheReadTokens)}</Table.Cell>
						<Table.Cell class="text-right">{formatTokens(row.cacheCreationTokens)}</Table.Cell>
						<Table.Cell class="text-right"
							>{hitRatio(row.cacheReadTokens, row.inputTokens)}</Table.Cell
						>
						<Table.Cell class="text-right">{row.affinityBreaks}</Table.Cell>
					</Table.Row>
				{:else}
					{#if !store.loading.totals}
						<Table.Row>
							<Table.Cell colspan={9} class="py-12 text-center text-muted-foreground"
								>No usage yet.</Table.Cell
							>
						</Table.Row>
					{/if}
				{/each}
			</Table.Body>
		</Table.Root>
	</section>

	<section class="flex flex-col gap-3" data-testid="usage-records">
		<h2>Records</h2>
		{#if store.errors.records}
			<p class="text-sm text-destructive" data-testid="usage-error">{store.errors.records}</p>
		{/if}
		<Table.Root>
			<Table.Header>
				<Table.Row>
					<Table.Head>Time</Table.Head>
					<Table.Head>Proxy key</Table.Head>
					<Table.Head>Virtual model</Table.Head>
					<Table.Head>Provider / key</Table.Head>
					<Table.Head>Model</Table.Head>
					<Table.Head>Status</Table.Head>
					<Table.Head class="text-right">Duration</Table.Head>
					<Table.Head class="text-right">In</Table.Head>
					<Table.Head class="text-right">Out</Table.Head>
					<Table.Head class="text-right">Cache read</Table.Head>
					<Table.Head class="text-right">Cache create</Table.Head>
					<Table.Head class="text-right">Hit</Table.Head>
					<Table.Head class="text-right">Steps</Table.Head>
					<Table.Head>Affinity</Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each store.records as r (r.id)}
					<Table.Row>
						<Table.Cell>{formatTime(r.createdAt)}</Table.Cell>
						<Table.Cell>{r.proxyKeyName}</Table.Cell>
						<Table.Cell>{r.virtualModel}</Table.Cell>
						<Table.Cell
							>{r.providerName ? `${r.providerName} / ${r.keyName ?? '-'}` : '-'}</Table.Cell
						>
						<Table.Cell>{r.model ?? '-'}</Table.Cell>
						<Table.Cell><Badge variant={statusVariant(r.status)}>{r.status}</Badge></Table.Cell>
						<Table.Cell class="text-right">{r.durationMs} ms</Table.Cell>
						<Table.Cell class="text-right">{formatTokens(r.inputTokens)}</Table.Cell>
						<Table.Cell class="text-right">{formatTokens(r.outputTokens)}</Table.Cell>
						<Table.Cell class="text-right">{formatTokens(r.cacheReadTokens)}</Table.Cell>
						<Table.Cell class="text-right">{formatTokens(r.cacheCreationTokens)}</Table.Cell>
						<Table.Cell class="text-right">{hitRatio(r.cacheReadTokens, r.inputTokens)}</Table.Cell>
						<Table.Cell class={cn('text-right', r.steps > 1 && 'font-bold text-destructive')}
							>{r.steps}</Table.Cell
						>
						<Table.Cell>
							{#if r.affinity}
								<Badge
									variant={affinityVariant[r.affinity as keyof typeof affinityVariant] ?? 'outline'}
									>{r.affinity}</Badge
								>
							{:else}
								-
							{/if}
						</Table.Cell>
					</Table.Row>
				{:else}
					{#if !store.loading.records}
						<Table.Row>
							<Table.Cell colspan={14} class="py-12 text-center text-muted-foreground"
								>No usage records.</Table.Cell
							>
						</Table.Row>
					{/if}
				{/each}
			</Table.Body>
		</Table.Root>
		<div class="flex flex-wrap items-center justify-end gap-3 text-sm">
			<span class="text-muted-foreground" data-testid="usage-range"
				>{store.total ? `${from}-${to}` : '0'} of {store.total}</span
			>
			<Button
				variant="outline"
				size="sm"
				disabled={!store.hasPrev}
				onclick={() => void store.setPage(store.page - 1)}>Prev</Button
			>
			<Button
				variant="outline"
				size="sm"
				disabled={!store.hasNext}
				onclick={() => void store.setPage(store.page + 1)}>Next</Button
			>
		</div>
	</section>
</div>
