<script lang="ts">
    import { QueryClient, QueryClientProvider } from "@tanstack/svelte-query";
    import { OverlayHost } from "@ui-sdk/svelte/overlays";
    import type { LayoutProps } from "./$types";

    let { children }: LayoutProps = $props();

    const queryClient = new QueryClient();
</script>

<QueryClientProvider client={queryClient}>
    <div class="flex flex-row">
        {@render children()}
    </div>
</QueryClientProvider>
<!-- renders confirm() questions (delete buttons) as alert dialogs -->
<OverlayHost />
