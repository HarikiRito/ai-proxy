<script lang="ts">
	import { cn, type WithElementRef } from '#src/utils.js';
	import type { HTMLAttributes } from 'svelte/elements';

	let {
		ref = $bindable(null),
		class: className,
		children,
		size = 'default',
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> & { size?: 'default' | 'sm' } = $props();
</script>

<div
	bind:this={ref}
	data-slot="card"
	data-size={size}
	class={cn(
		'group/card flex flex-col gap-3 overflow-hidden rounded-lg border bg-card py-(--card-spacing) text-sm text-card-foreground [--card-spacing:--spacing(4)]',
		className
	)}
	{...restProps}
>
	{@render children?.()}
</div>
