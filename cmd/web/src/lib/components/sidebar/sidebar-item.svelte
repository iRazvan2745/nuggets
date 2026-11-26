<script lang="ts">
    import type { Snippet } from "svelte";

    interface Props {
        href: string;
        current?: boolean;
        description?: string;
        leading?: Snippet;
        children: Snippet;
    }

    let { href, current = false, description, leading, children }: Props = $props();
</script>

<a
    {href}
    aria-current={current ? "page" : undefined}
    class="block px-4 py-3 hover:bg-muted focus-visible:bg-muted aria-[current=page]:bg-muted"
>
    <span class="flex items-center gap-2">
        {@render leading?.()}
        <span class="truncate">{@render children()}</span>
    </span>
    {#if description}
        <span class="block truncate text-xs text-muted-foreground">{description}</span>
    {/if}
</a>
