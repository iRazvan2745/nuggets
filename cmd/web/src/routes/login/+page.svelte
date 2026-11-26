<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { login, pb } from '#lib/pb/superuser.ts';

	let email = $state('');
	let password = $state('');
	let message = $state('');
	let signingIn = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		signingIn = true;
		message = '';
		try {
			await login(pb, email, password);
		} catch {
			message = 'Invalid email or password.';
			return;
		} finally {
			signingIn = false;
		}
		await goto(resolve('/(app)'));
	}
</script>

<svelte:head><title>Sign in · nuggets</title></svelte:head>

<main class="grid min-h-screen place-items-center p-4">
	<form onsubmit={submit} class="form flex w-full max-w-sm flex-col gap-4 text-sm">
		<h1 class="flex items-center gap-2 text-xl font-semibold">
			<img src="/nugget.png" alt="" height="24" width="24" />
			Sign in to Nuggets
		</h1>
		{#if message}
			<p role="alert" class="text-destructive">{message}</p>
		{/if}
		<label class="field">
			<span>Email</span>
			<input name="email" type="email" required autocomplete="username" bind:value={email} />
		</label>
		<label class="field">
			<span>Password</span>
			<input
				name="password"
				type="password"
				required
				autocomplete="current-password"
				bind:value={password}
			/>
		</label>
		<button type="submit" disabled={signingIn} class="btn btn-primary">
			{signingIn ? 'Signing in…' : 'Sign in'}
		</button>
	</form>
</main>
