<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '#src/utils.js';

	interface Props {
		message: string;
		bordered?: boolean;
		children?: Snippet;
	}

	const { message, bordered = true, children }: Props = $props();
</script>

<div
	class={cn(
		'flex flex-col items-center gap-4 px-6 py-12 text-center',
		bordered && 'rounded-lg border bg-card'
	)}
>
	<p class="text-muted-foreground">{message}</p>
	{@render children?.()}
</div>
