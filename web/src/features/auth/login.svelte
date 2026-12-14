<script lang="ts">
	import { onMount } from 'svelte';
	import AuthCard from './auth-card.svelte';
	import { createAuthStore } from './auth.svelte';

	const auth = createAuthStore();

	onMount(() => {
		void auth.init().then(() => auth.signIn());
	});
</script>

<AuthCard
	message={auth.status === 'error'
		? 'Sign-in is unavailable. Try again later.'
		: 'Redirecting to sign in...'}
/>
