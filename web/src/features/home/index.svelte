<script lang="ts">
	import { getContext, onMount } from 'svelte';
	import EmptyState from '#src/components/EmptyState.svelte';
	import PageHeader from '#src/components/PageHeader.svelte';
	import StatTile from '#src/components/StatTile.svelte';
	import { Badge } from '#src/components/ui/badge/index.js';
	import * as Table from '#src/components/ui/table/index.js';
	import { AUTH_FETCH_KEY } from '#src/features/auth/auth.svelte.js';
	import { baseUrls, curlExample } from '#src/features/proxykeys/connect.js';
	import CopyField from '#src/features/proxykeys/copy-field.svelte';
	import {
		createUsageStore,
		statusVariant,
		type AuthFetch
	} from '#src/features/usage/usage.svelte.js';
	import { createHealthStore } from './health.svelte';
	import { formatTime, formatTokens } from '#src/utils.js';

	const health = createHealthStore();
	const usage = createUsageStore(getContext<AuthFetch>(AUTH_FETCH_KEY));

	onMount(() => {
		void health.check();
		void usage.load();
	});

	const origin = window.location.origin;
	const urls = baseUrls(origin);
	const recent = $derived(usage.records.slice(0, 10));
	const errors = $derived(usage.totals.reduce((n, t) => n + t.errors, 0));
	const activeKeys = $derived(usage.proxyKeys.keys.filter((k) => k.status === 'active').length);
	const healthBadge = {
		checking: 'secondary',
		healthy: 'default',
		unhealthy: 'destructive'
	} as const;
</script>

<div class="flex flex-col gap-6">
	<PageHeader
		title="Home"
		description="Self-hosted OpenAI-compatible proxy: one key, many providers, smart routing."
	/>

	<div class="grid grid-cols-2 gap-4 lg:grid-cols-4">
		<StatTile label="Requests" value={usage.total} />
		<StatTile label="Errors" value={errors} />
		<StatTile label="Active proxy keys" value={activeKeys} />
		<div class="flex flex-col gap-1 rounded-lg border bg-card p-4" data-testid="health-indicator">
			<span class="text-xs font-medium text-muted-foreground">Backend</span>
			<span class="flex h-8 items-center">
				<Badge variant={healthBadge[health.status]}>{health.status}</Badge>
			</span>
		</div>
	</div>

	<section class="flex flex-col gap-3 rounded-lg border bg-card p-4">
		<h2>Quick start</h2>
		<CopyField label="OpenAI base URL" value={urls.openai} />
		<CopyField label="curl" value={curlExample(origin)} />
	</section>

	<section class="flex flex-col gap-3">
		<div class="flex items-center justify-between">
			<h2>Recent requests</h2>
			<a href="/usage" class="text-sm font-medium text-primary hover:underline">View all</a>
		</div>
		{#if recent.length}
			<Table.Root>
				<Table.Header>
					<Table.Row>
						<Table.Head>Time</Table.Head>
						<Table.Head>Model</Table.Head>
						<Table.Head class="hidden md:table-cell">Key</Table.Head>
						<Table.Head>Status</Table.Head>
						<Table.Head class="hidden text-right md:table-cell">Latency</Table.Head>
						<Table.Head class="hidden text-right md:table-cell">Tokens</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each recent as r (r.id)}
						<Table.Row>
							<Table.Cell>{formatTime(r.createdAt)}</Table.Cell>
							<Table.Cell class="max-w-32 truncate md:max-w-none"
								><code class="text-xs">{r.virtualModel}</code></Table.Cell
							>
							<Table.Cell class="hidden md:table-cell">{r.proxyKeyName}</Table.Cell>
							<Table.Cell><Badge variant={statusVariant(r.status)}>{r.status}</Badge></Table.Cell>
							<Table.Cell class="hidden text-right md:table-cell">{r.durationMs} ms</Table.Cell>
							<Table.Cell class="hidden text-right md:table-cell"
								>{formatTokens((r.inputTokens ?? 0) + (r.outputTokens ?? 0))}</Table.Cell
							>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{:else if !usage.loading.records}
			<EmptyState message="No requests yet." />
		{/if}
	</section>
</div>
