<script lang="ts">
    import { useQueryClient } from "@tanstack/svelte-query";
    import Check from "@lucide/svelte/icons/check";
    import Copy from "@lucide/svelte/icons/copy";
    import RefreshCw from "@lucide/svelte/icons/refresh-cw";
    import { confirm } from "@ui-sdk/svelte/alert-dialog";
    import { goto } from "$app/navigation";
    import { resolve } from "$app/paths";
    import { fieldErrors } from "#lib/pb/errors.ts";
    import DeleteButton from "#lib/components/delete-button.svelte";
    import { pb } from "#lib/pb/superuser.ts";
    import type { Instance } from "#lib/pb/types.ts";

    // `instance` edits it; without one, creates an instance (the hub generates its token).
    let { instance }: { instance?: Instance } = $props();

    // svelte-ignore state_referenced_locally (the form owns its copy once opened)
    let name = $state(instance?.name ?? "");
    let errors = $state<Record<string, string>>({});
    let saving = $state(false);
    let copied = $state(false);
    const queryClient = useQueryClient();

    async function submit(e: SubmitEvent) {
        e.preventDefault();
        saving = true;
        errors = {};
        try {
            const saved = instance
                ? await pb.collection("instances").update(instance.id, { name })
                : await pb.collection("instances").create({ name });
            await queryClient.invalidateQueries({ queryKey: ["instances"] });
            // A new instance goes to its edit page, which shows the worker setup it needs next.
            await goto(
                instance
                    ? resolve("/(app)/instances/[instance]", {
                          instance: saved.id,
                      })
                    : resolve("/(app)/instances/[instance]/edit", {
                          instance: saved.id,
                      }),
            );
        } catch (err) {
            errors = fieldErrors(err);
        } finally {
            saving = false;
        }
    }

    const setup = $derived(
        instance ? `HUB_URL=${location.origin}\nTOKEN=${instance.token}` : "",
    );
    async function copy() {
        await navigator.clipboard.writeText(setup);
        copied = true;
        setTimeout(() => (copied = false), 1500);
    }

    let regenerating = $state(false);
    async function regenerate() {
        if (!instance) return;
        const yes = await confirm({
            title: `Regenerate the token for "${instance.name}"?`,
            description:
                "Its worker stops working until you give it the new token and restart it.",
            confirmLabel: "Regenerate",
        });
        if (!yes) return;
        regenerating = true;
        errors = {};
        try {
            // the hub generates it with the same pattern as a new instance's
            await pb.collection("instances").update(instance.id, { "token:autogenerate": "" });
            await queryClient.invalidateQueries({ queryKey: ["instances"] });
        } catch (err) {
            errors = fieldErrors(err);
        } finally {
            regenerating = false;
        }
    }
</script>

<form onsubmit={submit} class="form flex max-w-xl flex-col gap-5 text-sm">
    <label class="field">
        <span>Name</span>
        <input required bind:value={name} aria-invalid={!!errors.name} />
        {#if errors.name}<p role="alert" class="text-xs text-destructive">
                {errors.name}
            </p>{/if}
    </label>

    {#if instance}
        <!-- Open until the worker first checks in; the token is a secret, so it's not shown otherwise. -->
        <details open={!instance.lastHealthCheckAt} class="rounded-md">
            <summary class="cursor-pointer select-none">Worker setup</summary>
            <div class="mt-3 flex items-start justify-between gap-4">
                <p class="text-muted-foreground">
                    Run the worker on this machine with these environment variables.
                    Add
                    <code>ALLOW_COMMANDS=true</code> only if plans may run shell commands
                    here.
                </p>
                <div class="flex shrink-0">
                <button
                    type="button"
                    onclick={copy}
                    aria-label={copied ? "Copied" : "Copy worker setup"}
                    title={copied ? "Copied" : "Copy worker setup"}
                    class="shrink-0 rounded-md p-2 text-muted-foreground hover:bg-muted hover:text-foreground"
                >
                    {#if copied}
                        <Check class="size-4" aria-hidden="true" />
                    {:else}
                        <Copy class="size-4" aria-hidden="true" />
                    {/if}
                </button>
                <button
                    type="button"
                    onclick={regenerate}
                    disabled={regenerating}
                    aria-label="Regenerate token"
                    title="Regenerate token"
                    class="rounded-md p-2 text-muted-foreground hover:bg-muted hover:text-foreground disabled:opacity-50"
                >
                    <RefreshCw class={["size-4", regenerating && "animate-spin"]} aria-hidden="true" />
                </button>
                </div>
            </div>
            <pre
                class="mt-3 overflow-x-auto rounded bg-muted p-3 font-mono text-xs">{setup}</pre>
        </details>
    {/if}

    {#if errors.form}<p role="alert" class="text-xs text-destructive">
            {errors.form}
        </p>{/if}

    <div class="flex flex-wrap gap-2">
        <button type="submit" disabled={saving} class="btn btn-primary">
            {saving ? "Saving…" : instance ? "Save" : "Create instance"}
        </button>
        <a
            href={instance
                ? resolve("/(app)/instances/[instance]", {
                      instance: instance.id,
                  })
                : resolve("/(app)/instances")}
            class="btn"
        >
            Cancel
        </a>
        {#if instance}
            <DeleteButton
                collection="instances"
                id={instance.id}
                title={`Delete instance "${instance.name}"?`}
                description="Its run history goes too, and so does every plan that runs only on it. Its worker stops working. Snapshots already in repositories are kept."
                then={resolve("/(app)/instances")}
            />
        {/if}
    </div>
</form>
