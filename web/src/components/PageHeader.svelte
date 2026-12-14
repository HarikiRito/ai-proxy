<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		title: string;
		description?: string;
		actions?: Snippet;
	}

	const { title, description, actions }: Props = $props();
</script>

<div class="flex flex-wrap items-center justify-between gap-3">
	<div class="flex flex-col gap-1">
		<h1>{title}</h1>
		{#if description}
			<p class="text-muted-foreground">{description}</p>
		{/if}
	</div>
	{#if actions}
		<div class="flex items-center gap-2">{@render actions()}</div>
	{/if}
</div>
