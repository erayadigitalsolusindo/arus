<script lang="ts">
  // Desain struk per outlet: urutan/blok, ukuran, garis, gaya baris barang, rata teks, logo. Font tetap bawaan printer.
  // Pratinjau = receiptHtml() yang sama dengan cetak lewat browser, jadi tata letak/pemotongan teks sesuai kenyataan.
  import { onMount } from 'svelte';
  import Modal from '#lib/components/Modal.svelte';
  import { outlets as api, type Outlet } from '#lib/outlets/api.ts';
  import { can } from '#lib/auth/session.svelte.ts';
  import { t } from '#lib/i18n/index.ts';
  import { errorMessage } from '#lib/i18n/errors.ts';
  import { loadReceiptSettings, printErrorMessage, printLines, receiptHtml, receiptLines, type Paper } from '#lib/pos/receipt.ts';
  import { sampleReceipt } from '#lib/pos/receiptSample.ts';
  import { DEFAULT_TEMPLATE, MAX_TEMPLATE, lintTemplate } from '#lib/pos/receiptTemplate.ts';
  import { BLOCKS, DEFAULT_STYLE, encodeLogo, fitLogoSize, logoFromPixels, logoDataUrl, normalizeStyle, parseLogo, type Logo, type ReceiptBlock, type ReceiptStyle } from '#lib/pos/receiptStyle.ts';

  let { outlet, onclose, onsaved }: { outlet: Outlet; onclose: () => void; onsaved: (msg: string) => void } = $props();

  const ro = !can('outlets', 'update');
  let loading = $state(true);
  let error = $state('');
  let saving = $state(false);
  let paper = $state<Paper>(loadReceiptSettings().paper);
  let kind = $state<'normal' | 'long'>('long');

  // Isi struk: 'blocks' = desain blok (template kosong), 'code' = template bertag.
  let mode = $state<'blocks' | 'code'>('blocks');
  let template = $state('');
  // Teks toko (disimpan di outlet; tampil sebagai {store.*} di template dan di blok Identitas toko/Kaki struk).
  // svelte-ignore state_referenced_locally
  let texts = $state({ address: outlet.address, phone: outlet.phone, header: outlet.receipt_header, footer: outlet.receipt_footer });

  let style = $state<ReceiptStyle>({ ...DEFAULT_STYLE });
  // Semua blok dalam urutan tampil; `on` = yang dicetak. Blok tersembunyi tetap di daftar agar bisa dinyalakan lagi.
  let order = $state<ReceiptBlock[]>([...BLOCKS]);
  let on = $state<Record<ReceiptBlock, boolean>>(Object.fromEntries(BLOCKS.map((b) => [b, true])) as Record<ReceiptBlock, boolean>);
  let logo = $state<Logo | null>(null);
  // Piksel asli unggahan, supaya ketebalan hitam bisa digeser tanpa unggah ulang.
  let src = $state<{ rgba: Uint8ClampedArray; w: number; h: number } | null>(null);
  let threshold = $state(160);

  function load(s: ReceiptStyle) {
    style = s;
    order = [...s.blocks, ...BLOCKS.filter((b) => !s.blocks.includes(b))];
    on = Object.fromEntries(BLOCKS.map((b) => [b, s.blocks.includes(b)])) as Record<ReceiptBlock, boolean>;
  }

  onMount(async () => {
    try {
      const d = await api.receiptDesign(outlet.id);
      load(normalizeStyle(d.style));
      logo = parseLogo(d.logo);
      template = d.template;
      mode = d.template.trim() ? 'code' : 'blocks';
    } catch (e) {
      error = `${t('outlets.design.loadFailed')} ${errorMessage(e)}`;
    } finally {
      loading = false;
    }
  });

  const current = $derived<ReceiptStyle>({ ...style, blocks: order.filter((b) => on[b]) });
  const logoStr = $derived(logo ? encodeLogo(logo) : '');
  const activeTemplate = $derived(mode === 'code' ? template : '');
  const lint = $derived(mode === 'code' ? lintTemplate(template) : []);
  const sample = $derived(
    sampleReceipt(
      { tenant_name: outlet.name, outlet_code: outlet.code, outlet_name: outlet.name, address: texts.address, phone: texts.phone, header: texts.header, footer: texts.footer, style: current, logo: logoStr, template: activeTemplate },
      kind
    )
  );
  const html = $derived(receiptHtml(receiptLines(sample, paper), paper));

  function move(i: number, d: -1 | 1) {
    const j = i + d;
    if (j < 0 || j >= order.length) return;
    const next = [...order];
    [next[i], next[j]] = [next[j], next[i]];
    order = next;
  }

  async function pickLogo(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    error = '';
    try {
      const bmp = await createImageBitmap(file);
      const { w, h } = fitLogoSize(bmp.width, bmp.height);
      const canvas = document.createElement('canvas');
      canvas.width = w;
      canvas.height = h;
      const ctx = canvas.getContext('2d', { willReadFrequently: true })!;
      ctx.fillStyle = '#fff';
      ctx.fillRect(0, 0, w, h);
      ctx.drawImage(bmp, 0, 0, w, h);
      src = { rgba: ctx.getImageData(0, 0, w, h).data, w, h };
      logo = logoFromPixels(src.rgba, w, h, threshold);
    } catch {
      error = t('outlets.design.logoInvalid');
    }
  }

  function rethreshold() {
    if (src) logo = logoFromPixels(src.rgba, src.w, src.h, threshold);
  }

  function removeLogo() {
    logo = null;
    src = null;
  }

  async function save() {
    saving = true;
    error = '';
    try {
      const t0 = { address: outlet.address, phone: outlet.phone, header: outlet.receipt_header, footer: outlet.receipt_footer };
      if (JSON.stringify(t0) !== JSON.stringify(texts)) {
        // PUT /outlets/{id} menerima semua bidang outlet: kirim ulang nilai yang tidak berubah.
        await api.update(outlet.id, {
          name: outlet.name, timezone: outlet.timezone, tax_store_pct: Number(outlet.tax_store_pct), tax_gov_pct: Number(outlet.tax_gov_pct), active: outlet.active,
          address: texts.address, phone: texts.phone, receipt_header: texts.header, receipt_footer: texts.footer, latitude: outlet.latitude, longitude: outlet.longitude
        });
      }
      await api.saveReceiptDesign(outlet.id, { style: current, logo: logoStr, template: activeTemplate });
      onsaved(t('outlets.design.saved'));
    } catch (e) {
      error = errorMessage(e);
    } finally {
      saving = false;
    }
  }

  let testing = $state(false);
  let testMsg = $state('');
  async function testPrint() {
    testing = true;
    testMsg = '';
    try {
      await printLines(receiptLines(sample, paper), { ...loadReceiptSettings(), paper });
      testMsg = t('outlets.design.printed');
    } catch (e) {
      error = printErrorMessage(e);
    } finally {
      testing = false;
    }
  }

  // Tinggi pratinjau mengikuti isi struk.
  let frame = $state<HTMLIFrameElement>();
  let frameH = $state(480);
  function fit() {
    const h = frame?.contentDocument?.body?.scrollHeight;
    if (h) frameH = h + 8;
  }

  const labelClass = 'text-[11.5px] font-semibold uppercase tracking-wide mb-1.5 block text-[var(--text-tertiary)]';
</script>

{#snippet seg<T extends string | number>(label: string, value: T, options: [T, string][], set: (v: T) => void)}
  <div>
    <span class={labelClass}>{label}</span>
    <div class="flex flex-wrap gap-1.5" role="group" aria-label={label}>
      {#each options as [v, text] (v)}
        <button type="button" class="btn !text-[12px] {value === v ? 'btn-primary' : 'btn-outline'}" aria-pressed={value === v} disabled={ro} onclick={() => set(v)}>{text}</button>
      {/each}
    </div>
  </div>
{/snippet}

<Modal title={t('outlets.design.title') + ' — ' + outlet.name} {onclose} xl>
  <div class="space-y-3">
    <p class="text-[12px] text-[var(--text-tertiary)]">{t('outlets.design.hint')}</p>
    {#if error}
      <div role="alert" class="flex items-start gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-danger"><i class="icon-circle-alert text-[14px] mt-px shrink-0"></i><span>{error}</span></div>
    {/if}
    {#if testMsg}
      <div role="status" class="flex items-center gap-2 rounded-lg px-3 py-2.5 text-[12.5px] badge-success"><i class="icon-circle-check text-[14px] shrink-0"></i><span>{testMsg}</span></div>
    {/if}

    <div class="grid gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(0,380px)]">
      <div class="space-y-4 min-w-0">
        <fieldset class="space-y-3 rounded-lg border border-[var(--border-subtle)] p-3">
          <legend class="px-1 {labelClass} !mb-0">{t('outlets.design.textsTitle')}</legend>
          {#each [['address', 'outlets.receipt.address', 2, 200], ['header', 'outlets.receipt.header', 2, 300], ['footer', 'outlets.receipt.footer', 3, 300]] as const as [key, label, rows, max] (key)}
            <div>
              <label for="rd-{key}" class={labelClass}>{t(label)}</label>
              <textarea id="rd-{key}" class="w-full field-control !h-auto py-2 font-mono text-[12px]" {rows} maxlength={max} bind:value={texts[key]} disabled={ro}></textarea>
            </div>
          {/each}
          <div>
            <label for="rd-phone" class={labelClass}>{t('outlets.receipt.phone')}</label>
            <input id="rd-phone" class="w-full field-control" maxlength="30" bind:value={texts.phone} disabled={ro} />
          </div>
        </fieldset>

        {@render seg(t('outlets.design.modeTitle'), mode, [['blocks', t('outlets.design.modeBlocks')], ['code', t('outlets.design.modeCode')]], (v) => {
          mode = v;
          if (v === 'code' && !template.trim()) template = DEFAULT_TEMPLATE;
        })}

        {#if mode === 'code'}
          <fieldset class="space-y-2 rounded-lg border border-[var(--border-subtle)] p-3">
            <legend class="px-1 {labelClass} !mb-0">{t('outlets.design.templateTitle')}</legend>
            <p class="text-[11px] text-[var(--text-tertiary)]">{t('outlets.design.templateHint')}</p>
            <textarea class="w-full field-control !h-auto py-2 font-mono text-[12px] leading-[1.45]" rows="16" spellcheck="false" maxlength={MAX_TEMPLATE} bind:value={template} disabled={ro} aria-label={t('outlets.design.templateTitle')}></textarea>
            {#if !template.trim()}<p class="text-[11.5px] text-[var(--text-tertiary)]">{t('outlets.design.templateEmpty')}</p>{/if}
            {#each lint as w (w.line + w.tag)}
              <p class="text-[11.5px] text-[var(--color-danger-600)]">{w.line ? t('outlets.design.lintUnknown', { line: w.line, tag: w.tag }) : t('outlets.design.lintUnpaired', { tag: w.tag })}</p>
            {/each}
            <div class="flex flex-wrap items-center gap-2">
              {#if !ro}<button type="button" class="btn btn-outline !text-[12px]" onclick={() => (template = DEFAULT_TEMPLATE)}>{t('outlets.design.useDefault')}</button>{/if}
              <span class="text-[11px] text-[var(--text-tertiary)]">{template.length}/{MAX_TEMPLATE}</span>
            </div>
            <details class="text-[11.5px]">
              <summary class="cursor-pointer font-semibold">{t('outlets.design.helpTitle')}</summary>
              <pre class="mt-1.5 whitespace-pre-wrap font-mono text-[11px] text-[var(--text-secondary)]">{t('outlets.design.help')}</pre>
            </details>
          </fieldset>
        {:else}
        <fieldset class="space-y-1.5">
          <legend class={labelClass}>{t('outlets.design.blocksTitle')}</legend>
          <p class="text-[11px] text-[var(--text-tertiary)]">{t('outlets.design.blocksHint')}</p>
          {#each order as b, i (b)}
            <div class="flex items-center gap-2 rounded-lg border border-[var(--border-subtle)] px-3 py-1.5">
              <label class="flex items-center gap-2 text-[12.5px] font-medium flex-1 cursor-pointer">
                <input type="checkbox" class="size-4 rounded accent-[var(--color-primary-600)]" bind:checked={on[b]} disabled={ro} />
                {t(`outlets.design.block_${b}`)}
              </label>
              <button type="button" class="header-icon-btn !size-7" aria-label={t('outlets.design.up')} disabled={ro || i === 0} onclick={() => move(i, -1)}><i class="icon-chevron-up text-[13px]"></i></button>
              <button type="button" class="header-icon-btn !size-7" aria-label={t('outlets.design.down')} disabled={ro || i === order.length - 1} onclick={() => move(i, 1)}><i class="icon-chevron-down text-[13px]"></i></button>
            </div>
          {/each}
        </fieldset>
        {/if}

        <div class="grid gap-3 sm:grid-cols-2">
          {@render seg(t('outlets.design.titleSize'), style.title_size, [[1, t('outlets.design.size1')], [2, t('outlets.design.size2')]], (v) => (style.title_size = v))}
          {@render seg(t('outlets.design.totalSize'), style.total_size, [[1, t('outlets.design.size1')], [2, t('outlets.design.size2')]], (v) => (style.total_size = v))}
          {#if mode === 'blocks'}{@render seg(t('outlets.design.align'), style.align, [['center', t('outlets.design.alignCenter')], ['left', t('outlets.design.alignLeft')]], (v) => (style.align = v))}{/if}
          {@render seg(t('outlets.design.rule'), style.rule, [['dash', t('outlets.design.ruleDash')], ['equal', t('outlets.design.ruleEqual')], ['dot', t('outlets.design.ruleDot')], ['none', t('outlets.design.ruleNone')]], (v) => (style.rule = v))}
        </div>
        {@render seg(t('outlets.design.itemStyle'), style.item_style, [['two', t('outlets.design.itemTwo')], ['one', t('outlets.design.itemOne')]], (v) => (style.item_style = v))}

        <fieldset class="space-y-2.5 rounded-lg border border-[var(--border-subtle)] p-3">
          <legend class="px-1 {labelClass} !mb-0">{t('outlets.design.logoTitle')}</legend>
          <p class="text-[11px] text-[var(--text-tertiary)]">{t('outlets.design.logoHint')}</p>
          <div class="flex flex-wrap items-center gap-2">
            {#if logo}
              <img alt="" src={logoDataUrl(logo)} class="max-h-16 max-w-[160px] border border-[var(--border-subtle)] bg-white" />
            {/if}
            {#if !ro}
              <label class="btn btn-outline !text-[12px] cursor-pointer">
                <i class="icon-upload text-[13px]"></i>{logo ? t('outlets.design.logoReplace') : t('outlets.design.logoUpload')}
                <input type="file" accept="image/*" class="sr-only" onchange={pickLogo} />
              </label>
              {#if logo}<button type="button" class="btn btn-ghost !text-[12px]" onclick={removeLogo}>{t('outlets.design.logoRemove')}</button>{/if}
            {/if}
          </div>
          {#if logo}
            <div class="grid gap-3 sm:grid-cols-2">
              <div>
                <label for="lg-pct" class={labelClass}>{t('outlets.design.logoSize')}: {style.logo_pct}%</label>
                <input id="lg-pct" type="range" min="20" max="100" step="5" class="w-full" bind:value={style.logo_pct} disabled={ro} />
              </div>
              {#if src}
                <div>
                  <label for="lg-th" class={labelClass}>{t('outlets.design.logoThreshold')}</label>
                  <input id="lg-th" type="range" min="40" max="230" step="5" class="w-full" bind:value={threshold} oninput={rethreshold} disabled={ro} />
                </div>
              {/if}
            </div>
          {/if}
        </fieldset>
      </div>

      <div class="space-y-2 min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <span class={labelClass + ' !mb-0 me-auto'}>{t('outlets.design.preview')}</span>
          {@render seg(t('outlets.design.paper'), paper, [[58, '58 mm'], [80, '80 mm']], (v) => (paper = v as Paper))}
        </div>
        <div class="flex gap-1.5" role="group" aria-label={t('outlets.design.sample')}>
          {#each [['normal', t('outlets.design.sampleNormal')], ['long', t('outlets.design.sampleLong')]] as [k, text] (k)}
            <button type="button" class="btn !text-[12px] {kind === k ? 'btn-primary' : 'btn-outline'}" aria-pressed={kind === k} onclick={() => (kind = k as 'normal' | 'long')}>{text}</button>
          {/each}
        </div>
        <div class="overflow-auto rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-sunken)] p-3 max-h-[70vh]">
          {#if loading}
            <p class="text-center text-[12px] text-[var(--text-tertiary)]">…</p>
          {:else}
            <iframe bind:this={frame} scrolling="no" title={t('outlets.design.preview')} srcdoc={html} onload={fit} class="block mx-auto bg-white shadow" style="width:{paper * 3.78}px;height:{frameH}px;border:0"></iframe>
          {/if}
        </div>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-2 pt-1">
      <button type="button" class="btn btn-outline !text-[12.5px]" disabled={testing || loading} onclick={testPrint}><i class="icon-printer text-[13px]"></i>{t('outlets.design.testPrint')}</button>
      {#if !ro}
        <button type="button" class="btn btn-ghost !text-[12.5px]" onclick={() => { load(normalizeStyle({})); removeLogo(); template = ''; mode = 'blocks'; }}>{t('outlets.design.reset')}</button>
      {/if}
      <div class="ms-auto flex gap-2">
        <button type="button" class="btn btn-outline !text-[12.5px]" onclick={onclose}>{t('outlets.close')}</button>
        {#if !ro}
          <button type="button" class="btn btn-primary !text-[12.5px] disabled:opacity-60" disabled={saving || loading} onclick={save}>{saving ? t('outlets.design.saving') : t('outlets.design.save')}</button>
        {/if}
      </div>
    </div>
  </div>
</Modal>
