<script lang="ts">
    import { useQueryClient } from '@tanstack/svelte-query';
    import { goto } from '$app/navigation';
    import { resolve } from '$app/paths';
    import { fieldErrors } from '#lib/pb/errors.ts';
    import DeleteButton from '#lib/components/delete-button.svelte';
    import { decodeToken, encodeToken, endpointURL, parseEndpoint } from '#lib/kopia-token.ts';
    import { pb } from '#lib/pb/superuser.ts';
    import type { Repository } from '#lib/pb/types.ts';

    // `repository` edits it; without one, creates a repository.
    let { repository }: { repository?: Repository } = $props();

    // svelte-ignore state_referenced_locally (the form owns its copy once opened)
    let name = $state(repository?.name ?? '');
    // svelte-ignore state_referenced_locally
    let verifyFilesPercent = $state(repository?.verifyFilesPercent ?? 0);
    // svelte-ignore state_referenced_locally
    const current = repository ? decodeToken(repository.connectToken) : null;
    const old = current?.storage.type === 's3' ? current.storage.config : {};
    const str = (v: unknown) => (typeof v === 'string' ? v : '');
    // S3 unless editing a repository on other storage, or with a token we can't read
    // svelte-ignore state_referenced_locally
    let mode = $state<'s3' | 'token'>(!repository || current?.storage.type === 's3' ? 's3' : 'token');
    let s3 = $state({
        endpoint: endpointURL(old),
        bucket: str(old.bucket),
        prefix: str(old.prefix),
        region: str(old.region),
        accessKeyID: str(old.accessKeyID)
    });
    // Secrets are never put back on screen; blank keeps the saved ones.
    let secretAccessKey = $state('');
    let password = $state('');
    let connectToken = $state('');
    let errors = $state<Record<string, string>>({});
    let saving = $state(false);
    const queryClient = useQueryClient();

    /** The kopia connect token to save, or "" to keep the saved one. */
    function token(): string {
        if (mode === 'token') return connectToken.trim();
        // config the form doesn't show (session token, custom CA…) is kept as it was
        const config = {
            ...old,
            ...s3,
            ...parseEndpoint(s3.endpoint),
            secretAccessKey: secretAccessKey || str(old.secretAccessKey)
        };
        return encodeToken({
            storage: { type: 's3', config },
            password: password || (current?.password ?? '')
        });
    }

    async function submit(e: SubmitEvent) {
        e.preventDefault();
        saving = true;
        errors = {};
        try {
            const t = token();
            const data = t ? { name, verifyFilesPercent, connectToken: t } : { name, verifyFilesPercent };
            const saved = repository
                ? await pb.collection('repositories').update(repository.id, data)
                : await pb.collection('repositories').create(data);
            await queryClient.invalidateQueries({ queryKey: ['repositories'] });
            // plans expand their repository's name
            await queryClient.invalidateQueries({ queryKey: ['plans'] });
            connectToken = secretAccessKey = password = '';
            await goto(resolve('/(app)/repositories/[repository]', { repository: saved.id }));
        } catch (err) {
            errors = fieldErrors(err);
        } finally {
            saving = false;
        }
    }
</script>

<form onsubmit={submit} class="form flex max-w-xl flex-col gap-5 text-sm">
    <label class="field">
        <span>Name</span>
        <input required bind:value={name} aria-invalid={!!errors.name} />
        {#if errors.name}<p role="alert" class="text-xs text-destructive">{errors.name}</p>{/if}
    </label>

    <fieldset class="field">
        <legend class="mb-1.5">Storage</legend>
        <div class="flex flex-wrap gap-x-5 gap-y-2">
            <label class="flex items-center gap-2">
                <input type="radio" value="s3" bind:group={mode} /> S3-compatible
            </label>
            <label class="flex items-center gap-2">
                <input type="radio" value="token" bind:group={mode} /> Kopia connect token
                <span class="text-muted-foreground">(other storage)</span>
            </label>
        </div>
    </fieldset>

    {#if mode === 's3'}
        <p class="text-xs text-muted-foreground">
            AWS S3, Cloudflare R2, Backblaze B2, MinIO, Garage… After saving, the page checks the bucket
            and offers to initialize a kopia repository there if it has none.
        </p>
        <label class="field">
            <span>Endpoint</span>
            <input
                required
                bind:value={s3.endpoint}
                placeholder="https://s3.eu-central-1.amazonaws.com"
                spellcheck="false"
                class="font-mono"
            />
            <span class="text-xs text-muted-foreground"
                >Start it with <code>http://</code> to connect without TLS.</span
            >
        </label>
        <div class="grid gap-5 sm:grid-cols-2">
            <label class="field">
                <span>Bucket</span>
                <input required bind:value={s3.bucket} spellcheck="false" class="font-mono" />
            </label>
            <label class="field">
                <span>Prefix <span class="text-muted-foreground">(optional)</span></span>
                <input bind:value={s3.prefix} placeholder="nuggets/" spellcheck="false" class="font-mono" />
            </label>
            <label class="field">
                <span>Region <span class="text-muted-foreground">(optional)</span></span>
                <input
                    bind:value={s3.region}
                    placeholder="us-east-1"
                    spellcheck="false"
                    class="font-mono"
                />
            </label>
            <label class="field">
                <span>Access key ID</span>
                <input
                    required
                    bind:value={s3.accessKeyID}
                    autocomplete="off"
                    spellcheck="false"
                    class="font-mono"
                />
            </label>
        </div>
        <label class="field">
            <span>Secret access key</span>
            <input
                type="password"
                required={!old.secretAccessKey}
                bind:value={secretAccessKey}
                autocomplete="off"
                placeholder={old.secretAccessKey ? 'Unchanged' : ''}
            />
        </label>
        <label class="field">
            <span>Repository password</span>
            <span class="text-xs text-muted-foreground">
                Encrypts the backups: set it here for a new repository, or enter the existing repository's
                password. Keep a copy elsewhere; without it the backups can't be restored.
            </span>
            <input
                type="password"
                required={!current?.password}
                bind:value={password}
                autocomplete="new-password"
                placeholder={current?.password ? 'Unchanged' : ''}
            />
        </label>
    {:else}
        <label class="field">
            <span>Connect token</span>
            <span class="text-xs text-muted-foreground">
                The token from <code>kopia repository status -t -s</code>, run where the repository is
                connected. It includes the repository password.{repository
                    ? ' Leave blank to keep the current one.'
                    : ''}
            </span>
            <textarea
                required={!repository}
                rows="4"
                bind:value={connectToken}
                autocomplete="off"
                spellcheck="false"
                class="font-mono text-xs"
                aria-invalid={!!errors.connectToken}></textarea>
        </label>
    {/if}
    {#if errors.connectToken}<p role="alert" class="text-xs text-destructive">
            {errors.connectToken}
        </p>{/if}

    <label class="field">
        <span>Verify files <span class="text-muted-foreground">(% of files, daily)</span></span>
        <input
            type="number"
            min="0"
            max="100"
            step="0.1"
            bind:value={verifyFilesPercent}
            class="font-mono"
            aria-invalid={!!errors.verifyFilesPercent}
        />
        <span class="text-xs text-muted-foreground">
            The daily health check always checks every snapshot's data is in storage. It also downloads and
            decrypts this share of the files, picked at random, which costs egress on cloud storage. 0 checks
            only that the data exists.
        </span>
        {#if errors.verifyFilesPercent}<p role="alert" class="text-xs text-destructive">
                {errors.verifyFilesPercent}
            </p>{/if}
    </label>

    {#if errors.form}<p role="alert" class="text-xs text-destructive">{errors.form}</p>{/if}

    <div class="flex flex-wrap gap-2">
        <button type="submit" disabled={saving} class="btn btn-primary">
            {saving ? 'Saving…' : repository ? 'Save' : 'Create repository'}
        </button>
        {#if !repository}
            <a href={resolve('/(app)/repositories')} class="btn">Cancel</a>
        {:else}
            <!-- The hub refuses while any plan still uses it ("required relation reference"). -->
            <DeleteButton
                collection="repositories"
                id={repository.id}
                title={`Remove repository "${repository.name}"?`}
                description="Nuggets forgets it; the kopia repository and its snapshots are not touched. Plans that still use it have to be moved or deleted first."
                then={resolve('/(app)/repositories')}
            />
        {/if}
    </div>
</form>
