<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { login, pb } from '#lib/pb/superuser.ts';

	let email = $state('');
	let password = $state('');
	let message = $state('');

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		try {
			await login(pb, email, password);
		} catch {
			message = 'Invalid email or password.';
			return;
		}
		await goto(resolve('/(app)'));
	}
</script>

<svelte:head><title>Sign in · nuggets</title></svelte:head>

<main class="grid min-h-screen place-items-center p-4">
	<form onsubmit={submit} class="flex w-full max-w-sm flex-col gap-4">
		<h1 class="text-xl font-semibold">Sign in</h1>
		{#if message}
			<p role="alert" class="text-sm text-red-600">{message}</p>
		{/if}
		<label class="flex flex-col gap-1 text-sm">
			Email
			<input
				name="email"
				type="email"
				required
				autocomplete="username"
				bind:value={email}
				class="rounded border px-3 py-2"
			/>
		</label>
		<label class="flex flex-col gap-1 text-sm">
			Password
			<input
				name="password"
				type="password"
				required
				autocomplete="current-password"
				bind:value={password}
				class="rounded border px-3 py-2"
			/>
		</label>
		<button class="rounded bg-black px-3 py-2 text-white">Sign in</button>
	</form>
</main>
