<script lang="ts">
  // Tombol kecil di sebelah pesan error: klik membuka panel akordeon (bukan balon melayang, supaya tak terpotong layar
  // dan tak tertutup tak sengaja oleh klik di luar — hanya tombol ini atau "Tutup" yang menutupnya). Jawaban pertama
  // dari prompt otomatis; pengguna bisa menanya lanjutan (percakapan sementara, tak tersimpan ke riwayat).
  import { ai, type ChatMessage } from '#lib/ai/api.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { t } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import MarkdownView from '#lib/components/MarkdownView.svelte';

  let { message, context = '' }: { message: string; context?: string } = $props();

  let open = $state(false);
  let sending = $state(false);
  let askErr = $state('');
  let asked = false;
  let follow = $state('');
  // Riwayat penuh dikirim ke API tiap giliran (temporary: server tidak menyimpan state). display = yang tampil (tanpa prompt otomatis awal).
  let history: ChatMessage[] = [];
  let display = $state<{ role: 'user' | 'assistant'; content: string }[]>([]);

  async function send(messages: ChatMessage[]) {
    sending = true;
    askErr = '';
    try {
      const res = await ai.chat(messages, undefined, { temporary: true });
      history = [...messages, { role: 'assistant', content: res.reply }];
      display = [...display, { role: 'assistant', content: res.reply }];
    } catch (e) {
      askErr = errorMessage(e);
    } finally {
      sending = false;
    }
  }

  function toggle() {
    open = !open;
    if (open && !asked) {
      asked = true;
      // Format 3 bagian hanya untuk balasan pertama ini; susulan dijawab natural (lihat instruksi di akhir) agar tidak
      // mengulang template yang sama saat pengguna minta sesuatu yang spesifik (mis. "tolong betulkan").
      const q =
        `Pengguna aplikasi akuntansi/kasir melihat pesan error berikut${context ? ' di halaman "' + context + '"' : ''} dan tidak tahu artinya. ` +
        'Jawab singkat dalam bahasa yang sama dengan error ini, dalam 3 bagian: ' +
        '(1) apa penyebabnya, (2) langkah konkret untuk memperbaikinya di aplikasi ini, (3) tutup dengan satu pertanyaan singkat yang meminta pengguna memutuskan langkah mana yang mau diambil. ' +
        'Bila error ini menyebut jurnal tidak seimbang dan ada tanggal/outlet yang bisa disimpulkan, panggil dulu tool journal_mismatch_check ' +
        'untuk rentang tanggal itu dan sebutkan nomor nota spesifik yang menyebabkannya (bukan cuma bilang "tidak seimbang" secara umum); ' +
        'bila tool itu tidak menemukan nota janggal, katakan begitu.\n\n' +
        `Pesan error:\n${message}\n\n` +
        '(Format 3 bagian di atas hanya untuk balasan ini. Untuk setiap pesan susulan setelah ini, jawab natural seperti ' +
        'obrolan biasa sesuai yang ditanya/diminta pengguna, tidak perlu mengulang format itu. Kamu tidak bisa mengedit atau ' +
        'menyimpan data aplikasi ini secara langsung -- jika pengguna memintamu melakukan sesuatu di aplikasi (mis. "betulkan", ' +
        '"buatkan", "simpan"), katakan dengan jelas bahwa kamu tidak bisa melakukannya, lalu tuntun langkah-langkah persis yang ' +
        'perlu pengguna klik/isi sendiri -- untuk jurnal draf tidak seimbang karena nota yang janggal, itu artinya: koreksi nota ' +
        'tersebut (atau catatan pembayarannya), lalu klik "Generate Auto Drafts" lagi agar draf jurnalnya dihitung ulang.)';
      void send([{ role: 'user', content: q }]);
    }
  }

  function sendFollowup() {
    const text = follow.trim();
    if (!text || sending) return;
    follow = '';
    display = [...display, { role: 'user', content: text }];
    void send([...history, { role: 'user', content: text }]);
  }
</script>

{#if can('ai_assistant')}
  <button type="button" class="ask-ai-btn" onclick={toggle} aria-expanded={open}>
    <i class="icon-sparkles text-[13px]" aria-hidden="true"></i>{t('common.askAi.button')}
  </button>
  {#if open}
    <div class="ask-ai-panel">
      <div class="ask-ai-head">
        <span class="font-semibold"><i class="icon-sparkles text-[12px]" aria-hidden="true"></i> {t('common.askAi.button')}</span>
        <button type="button" class="ask-ai-close" onclick={() => (open = false)} aria-label={t('common.close')}><i class="icon-x text-[13px]"></i></button>
      </div>
      <div class="ask-ai-body">
        {#each display as m, i (i)}
          {#if m.role === 'assistant'}
            <MarkdownView source={m.content} class="text-[12.5px]" />
          {:else}
            <div class="ask-ai-user">{m.content}</div>
          {/if}
        {/each}
        {#if sending}
          <span class="flex items-center gap-2 text-[12.5px] opacity-70"><i class="icon-loader-circle animate-spin text-[14px]"></i>{t('common.askAi.thinking')}</span>
        {/if}
        {#if askErr}
          <span class="text-[12.5px] text-[var(--color-danger-600)]">{askErr}</span>
        {/if}
      </div>
      {#if display.length > 0 && !sending}
        <form class="ask-ai-form" onsubmit={(e) => (e.preventDefault(), sendFollowup())}>
          <input class="ask-ai-input" type="text" placeholder={t('common.askAi.followup')} bind:value={follow} />
          <button type="submit" class="ask-ai-send" disabled={!follow.trim()} aria-label={t('common.askAi.send')}><i class="icon-send text-[13px]"></i></button>
        </form>
      {/if}
    </div>
  {/if}
{/if}

<style>
  .ask-ai-btn {
    display: inline-flex; align-items: center; gap: 0.3rem; font-size: 12px; font-weight: 600; line-height: 1;
    color: var(--color-primary-600); padding: 0.3rem 0.55rem; border-radius: 999px; border: 1px solid var(--color-primary-200);
    background: var(--surface-base); white-space: nowrap;
  }
  .ask-ai-btn:hover { background: var(--color-primary-50); }
  /* flex-basis: 100% di dalam induk flex-wrap (ErrorAlert) membuat panel melebar penuh di baris baru, bukan balon melayang. */
  .ask-ai-panel {
    flex-basis: 100%; width: 100%; margin-top: 0.5rem; border-radius: 10px; background: var(--surface-base);
    border: 1px solid var(--border-subtle); box-shadow: 0 2px 10px rgb(0 0 0 / 0.06); overflow: hidden;
  }
  .ask-ai-head {
    display: flex; align-items: center; justify-content: space-between; padding: 0.5rem 0.75rem;
    border-bottom: 1px solid var(--border-subtle); font-size: 12px; color: var(--text-secondary);
  }
  .ask-ai-close { display: inline-flex; padding: 0.15rem; border-radius: 6px; color: var(--text-tertiary); }
  .ask-ai-close:hover { background: var(--surface-sunken); }
  .ask-ai-body { padding: 0.75rem; max-height: 20rem; overflow-y: auto; display: flex; flex-direction: column; gap: 0.6rem; }
  .ask-ai-user {
    align-self: flex-end; max-width: 85%; font-size: 12.5px; padding: 0.4rem 0.65rem; border-radius: 8px;
    background: var(--color-primary-50); color: var(--text-primary);
  }
  .ask-ai-form { display: flex; gap: 0.4rem; padding: 0.6rem 0.75rem; border-top: 1px solid var(--border-subtle); }
  .ask-ai-input {
    flex: 1; min-width: 0; font-size: 12.5px; padding: 0.4rem 0.6rem; border-radius: 8px; border: 1px solid var(--border-subtle);
    background: var(--surface-base);
  }
  .ask-ai-send {
    display: inline-flex; align-items: center; justify-content: center; width: 2rem; border-radius: 8px;
    background: var(--color-primary-600); color: #fff;
  }
  .ask-ai-send:disabled { opacity: 0.5; }
</style>
