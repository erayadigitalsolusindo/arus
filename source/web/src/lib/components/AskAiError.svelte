<script lang="ts">
  // Tombol kecil di sebelah pesan error: klik memanggil AI (sekali per error, percakapan sementara/tak disimpan)
  // dan menampilkan jawabannya sebagai balon. Hanya tampil bila tenant punya izin ai_assistant.
  import { ai } from '#lib/ai/api.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { t } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import MarkdownView from '#lib/components/MarkdownView.svelte';

  let { message, context = '' }: { message: string; context?: string } = $props();

  let open = $state(false);
  let loading = $state(false);
  let answer = $state('');
  let askErr = $state('');
  let asked = false;

  async function toggle() {
    open = !open;
    if (!open || asked) return;
    asked = true;
    loading = true;
    try {
      // Diminta menjawab dalam 3 bagian agar pengguna bisa langsung memutuskan (AI tidak mengeksekusi apa pun, hanya menyarankan).
      const q =
        `Pengguna aplikasi akuntansi/kasir melihat pesan error berikut${context ? ' di halaman "' + context + '"' : ''} dan tidak tahu artinya. ` +
        'Jawab singkat dalam bahasa yang sama dengan error ini, dalam 3 bagian: ' +
        '(1) apa penyebabnya, (2) langkah konkret untuk memperbaikinya di aplikasi ini, (3) tutup dengan satu pertanyaan singkat yang meminta pengguna memutuskan langkah mana yang mau diambil (ingat: kamu hanya menyarankan, pengguna yang mengerjakan dan memutuskan).\n\n' +
        `Pesan error:\n${message}`;
      const res = await ai.chat([{ role: 'user', content: q }], undefined, { temporary: true });
      answer = res.reply;
    } catch (e) {
      askErr = errorMessage(e);
    } finally {
      loading = false;
    }
  }
</script>

{#if can('ai_assistant')}
  <div class="ask-ai">
    <button type="button" class="ask-ai-btn" onclick={toggle} aria-expanded={open}>
      <i class="icon-sparkles text-[13px]" aria-hidden="true"></i>{t('common.askAi.button')}
    </button>
    {#if open}
      <div class="ask-ai-backdrop" onclick={() => (open = false)} aria-hidden="true"></div>
      <div class="ask-ai-balloon" role="dialog">
        <div class="ask-ai-arrow" aria-hidden="true"></div>
        {#if loading}
          <span class="flex items-center gap-2 text-[12.5px] opacity-70"><i class="icon-loader-circle animate-spin text-[14px]"></i>{t('common.askAi.thinking')}</span>
        {:else if askErr}
          <span class="text-[12.5px]">{askErr}</span>
        {:else}
          <MarkdownView source={answer} class="text-[12.5px]" />
        {/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .ask-ai { position: relative; display: inline-block; }
  .ask-ai-btn {
    display: inline-flex; align-items: center; gap: 0.3rem; font-size: 12px; font-weight: 600; line-height: 1;
    color: var(--color-primary-600); padding: 0.3rem 0.55rem; border-radius: 999px; border: 1px solid var(--color-primary-200);
    background: var(--surface-base); white-space: nowrap;
  }
  .ask-ai-btn:hover { background: var(--color-primary-50); }
  .ask-ai-backdrop { position: fixed; inset: 0; z-index: 40; }
  .ask-ai-balloon {
    position: absolute; z-index: 50; top: calc(100% + 10px); inset-inline-start: 0; width: min(22rem, 85vw); max-height: 16rem;
    overflow-y: auto; padding: 0.65rem 0.8rem; border-radius: 10px; background: var(--surface-base);
    border: 1px solid var(--border-subtle); box-shadow: 0 8px 24px rgb(0 0 0 / 0.14);
  }
  .ask-ai-arrow {
    position: absolute; top: -6px; inset-inline-start: 14px; width: 11px; height: 11px; background: var(--surface-base);
    border-inline-start: 1px solid var(--border-subtle); border-top: 1px solid var(--border-subtle); transform: rotate(45deg);
  }
</style>
