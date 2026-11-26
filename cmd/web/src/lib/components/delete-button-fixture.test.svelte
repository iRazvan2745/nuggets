<script lang="ts">
    import { OverlayHost } from "@ui-sdk/svelte/overlays";
    import DeleteButton from "./delete-button.svelte";
</script>

<DeleteButton collection="plans" id="p1" title={'Delete plan "irazz"?'} description="Its run history goes too." then="/plans" />
<OverlayHost />
