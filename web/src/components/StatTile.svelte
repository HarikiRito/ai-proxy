<script lang="ts">
	interface Props {
		label: string;
		value: string | number;
	}

	const { label, value }: Props = $props();
</script>

<div class="flex flex-col gap-1 rounded-lg border bg-card p-4">
	<span class="text-xs font-medium text-muted-foreground">{label}</span>
	<span class="text-2xl leading-8 font-semibold"
		>{typeof value === 'number' ? value.toLocaleString() : value}</span
	>
</div>
