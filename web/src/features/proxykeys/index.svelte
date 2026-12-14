<script lang="ts">
	import { getContext, onMount } from 'svelte';
	import { Badge } from '#src/components/ui/badge/index.js';
	import { Button } from '#src/components/ui/button/index.js';
	import * as Dialog from '#src/components/ui/dialog/index.js';
	import { Input } from '#src/components/ui/input/index.js';
	import { Label } from '#src/components/ui/label/index.js';
	import EmptyState from '#src/components/EmptyState.svelte';
	import PageHeader from '#src/components/PageHeader.svelte';
	import * as Table from '#src/components/ui/table/index.js';
	import { Textarea } from '#src/components/ui/textarea/index.js';
	import { formatTime as formatDate } from '#src/utils.js';
	import { AUTH_FETCH_KEY } from '#src/features/auth/auth.svelte.js';
	import { baseUrls, curlExample } from './connect';
	import CopyField from './copy-field.svelte';
	import {
		createProxyKeysStore,
		parseModels,
		type AuthFetch,
		type ProxyKey
	} from './proxykeys.svelte';

	const store = createProxyKeysStore(getContext<AuthFetch>(AUTH_FETCH_KEY));

	let createOpen = $state(false);
	let name = $state('');
	let modelsText = $state('');
	let editTarget = $state<ProxyKey | null>(null);
	let editText = $state('');

	onMount(() => {
		void store.load();
	});

	function create(event: SubmitEvent) {
		event.preventDefault();
		void store.create(name, parseModels(modelsText)).then((ok) => {
			if (!ok) return;
			name = '';
			modelsText = '';
			createOpen = false;
		});
	}

	function openEdit(key: ProxyKey) {
		store.clearError();
		editTarget = key;
		editText = key.allowedModels.join('\n');
	}

	function saveEdit(event: SubmitEvent) {
		event.preventDefault();
		if (!editTarget) return;
		void store.setAllowedModels(editTarget.id, parseModels(editText)).then((ok) => {
			if (ok) editTarget = null;
		});
	}

	function revoke(key: ProxyKey) {
		if (confirm(`Revoke key ${key.name}? Clients using it stop working immediately.`)) {
			void store.revoke(key.id);
		}
	}

	const origin = window.location.origin;
	const urls = baseUrls(origin);

	const formatTime = (iso: string | null) => (iso ? formatDate(iso) : 'never');
</script>

<div class="flex flex-col gap-6">
	<PageHeader title="Proxy keys" description="Keys your clients use to call the proxy.">
		{#snippet actions()}
			<Button onclick={() => (createOpen = true)}>Create key</Button>
		{/snippet}
	</PageHeader>

	<section class="flex flex-col gap-3 rounded-lg border bg-card p-4">
		<h2>Connect</h2>
		<CopyField label="OpenAI base URL" value={urls.openai} />
		<CopyField label="Anthropic base URL" value={urls.anthropic} />
		<CopyField label="curl" value={curlExample(origin)} />
	</section>

	{#if store.error && !editTarget && !createOpen}
		<p class="text-sm text-destructive" data-testid="proxykeys-error">{store.error}</p>
	{/if}

	{#if store.keys.length}
		<Table.Root>
			<Table.Header>
				<Table.Row>
					<Table.Head>Name</Table.Head>
					<Table.Head class="hidden md:table-cell">Allowed models</Table.Head>
					<Table.Head class="hidden md:table-cell">Created</Table.Head>
					<Table.Head class="hidden md:table-cell">Last used</Table.Head>
					<Table.Head class="hidden md:table-cell">Status</Table.Head>
					<Table.Head></Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each store.keys as key (key.id)}
					<Table.Row>
						<Table.Cell class="font-semibold">
							<div class="flex flex-col items-start gap-1">
								{key.name}
								<Badge class="md:hidden" variant={key.status === 'active' ? 'default' : 'secondary'}
									>{key.status}</Badge
								>
							</div>
						</Table.Cell>
						<Table.Cell class="hidden max-w-56 truncate md:table-cell">
							{#if key.allowedModels.length}
								<code class="text-xs">{key.allowedModels.join(', ')}</code>
							{:else}
								<span class="text-muted-foreground">all models</span>
							{/if}
						</Table.Cell>
						<Table.Cell class="hidden text-muted-foreground md:table-cell"
							>{formatTime(key.createdAt)}</Table.Cell
						>
						<Table.Cell class="hidden text-muted-foreground md:table-cell"
							>{formatTime(key.lastUsedAt)}</Table.Cell
						>
						<Table.Cell class="hidden md:table-cell">
							<Badge variant={key.status === 'active' ? 'default' : 'secondary'}>{key.status}</Badge
							>
						</Table.Cell>
						<Table.Cell class="text-right whitespace-normal">
							<div class="flex flex-wrap justify-end">
								<Button variant="ghost" size="sm" onclick={() => openEdit(key)}>Edit models</Button>
								{#if key.status === 'active'}
									<Button variant="destructive" size="sm" onclick={() => revoke(key)}>Revoke</Button
									>
								{/if}
							</div>
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	{:else if !store.loading}
		<EmptyState message="No keys. Create one to call the proxy.">
			<Button onclick={() => (createOpen = true)}>Create key</Button>
		</EmptyState>
	{/if}
</div>

<Dialog.Root bind:open={createOpen}>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>Create key</Dialog.Title>
		</Dialog.Header>
		<form class="flex flex-col gap-4" onsubmit={create}>
			<div class="flex flex-col gap-2">
				<Label for="pk-name">Name</Label>
				<Input id="pk-name" bind:value={name} />
			</div>
			<div class="flex flex-col gap-2">
				<Label for="pk-models">Allowed models (optional)</Label>
				<Textarea
					id="pk-models"
					placeholder="One per line or comma separated; empty allows all models"
					bind:value={modelsText}
				/>
			</div>
			{#if store.error}
				<p class="text-sm text-destructive">{store.error}</p>
			{/if}
			<Dialog.Footer>
				<Button type="submit">Create key</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root
	open={store.revealed !== null}
	onOpenChange={(open) => {
		if (!open) store.dismissReveal();
	}}
>
	<Dialog.Content
		interactOutsideBehavior="ignore"
		escapeKeydownBehavior="ignore"
		showCloseButton={false}
	>
		<Dialog.Header>
			<Dialog.Title>Key {store.revealed?.name} created</Dialog.Title>
			<Dialog.Description>Copy this key now. It cannot be shown again.</Dialog.Description>
		</Dialog.Header>
		<code
			class="rounded-md border bg-muted px-3 py-2 text-[13px] break-all"
			data-testid="proxykey-secret"
		>
			{store.revealed?.secret}
		</code>
		{#if store.revealed}
			<CopyField label="OpenAI base URL" value={urls.openai} />
			<CopyField label="curl" value={curlExample(origin, store.revealed.secret)} />
		{/if}
		{#if store.error}
			<p class="text-sm text-destructive">{store.error}</p>
		{/if}
		<Dialog.Footer>
			<Button variant="outline" onclick={() => void store.copy()}>
				{store.copied ? 'Copied' : 'Copy'}
			</Button>
			<Button onclick={store.dismissReveal}>Done</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>

<Dialog.Root
	open={editTarget !== null}
	onOpenChange={(open) => {
		if (!open) editTarget = null;
	}}
>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>Allowed models for {editTarget?.name}</Dialog.Title>
			<Dialog.Description
				>One per line or comma separated; empty allows all models.</Dialog.Description
			>
		</Dialog.Header>
		<form class="flex flex-col gap-4" onsubmit={saveEdit}>
			<Textarea bind:value={editText} />
			{#if store.error}
				<p class="text-sm text-destructive">{store.error}</p>
			{/if}
			<Dialog.Footer>
				<Button type="submit">Save</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
