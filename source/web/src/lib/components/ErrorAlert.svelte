<script lang="ts">
  // Banner error standar (role="alert", badge-danger) + tombol Tanya AI. Pengganti markup banner yang berulang di tiap halaman.
  import AskAiError from '#lib/components/AskAiError.svelte';

  let { message, context = '' }: { message: string; context?: string } = $props();
</script>

<div role="alert" class="flex flex-wrap items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-danger">
  <i class="icon-circle-alert text-[14px] shrink-0"></i><span class="flex-1">{message}</span><AskAiError {message} {context} />
</div>
