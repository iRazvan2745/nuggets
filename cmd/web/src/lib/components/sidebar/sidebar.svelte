<script lang="ts">
    import type { Snippet } from "svelte";
    import type { ClassValue } from "svelte/elements";
    import ChevronLeft from "@lucide/svelte/icons/chevron-left";
    import { Separator } from "@ui-sdk/svelte/separator";
    import {
        ScrollArea,
        ScrollAreaContent,
        ScrollAreaScrollbar,
        ScrollAreaThumb,
        ScrollAreaViewport,
    } from "@ui-sdk/svelte/scroll-area";

    interface Props {
        label: string;
        back?: { href: string; label: string };
        header?: Snippet;
        /** Buttons at the end of the header row, beside (not inside) the back link. */
        actions?: Snippet;
        footer?: Snippet;
        children: Snippet;
        class?: ClassValue;
    }

    let { label, back, header, actions, footer, children, class: className }: Props = $props();
</script>

<!-- sticky: stays in view while the page beside it scrolls -->
<aside class={["sticky top-0 flex h-screen w-xs shrink-0 flex-col border-r", className]}>
    {#if header || back}
        <div class="flex items-center">
            {#if back}
                <a
                    href={back.href}
                    class="group flex flex-1 items-center gap-1 p-4 font-semibold hover:bg-muted focus-visible:bg-muted"
                >
                    <ChevronLeft
                        class="-ml-1 size-4 text-muted-foreground group-hover:text-foreground"
                        aria-hidden="true"
                    />
                    {@render header?.()}
                    <span class="sr-only">({back.label})</span>
                </a>
            {:else}
                <div class="flex-1 p-4 font-semibold">{@render header?.()}</div>
            {/if}
            {@render actions?.()}
        </div>
        <Separator class="h-px shrink-0 bg-border" />
    {/if}
    <ScrollArea class="relative min-h-0 flex-1">
        <ScrollAreaViewport aria-label={label} class="h-full w-full">
            <ScrollAreaContent>
                <nav aria-label={label} class="flex flex-col">
                    {@render children()}
                </nav>
            </ScrollAreaContent>
        </ScrollAreaViewport>
        <ScrollAreaScrollbar
            class="flex w-2 p-0.5 opacity-0 transition-opacity data-visible:opacity-100"
        >
            <ScrollAreaThumb class="w-full rounded-full bg-border" />
        </ScrollAreaScrollbar>
    </ScrollArea>
    {#if footer}
        <Separator class="h-px shrink-0 bg-border" />
        <div class="flex">{@render footer()}</div>
    {/if}
</aside>
