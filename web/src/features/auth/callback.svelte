<script lang="ts">
	import { onMount } from 'svelte';
	import AuthCard from './auth-card.svelte';
	import { createAuthStore } from './auth.svelte';

	const auth = createAuthStore();

	onMount(() => {
		void auth.init();
	});
</script>

<AuthCard message={auth.status === 'error' ? 'Sign-in failed. Try again.' : 'Signing you in...'} />
