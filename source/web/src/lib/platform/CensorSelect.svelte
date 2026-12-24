<script lang="ts">
  import { t } from '#lib/i18n/index.ts';
  import Select from '#lib/components/Select.svelte';
  import { censor, CENSOR_MODES } from './censor.svelte.ts';

  const options = $derived(CENSOR_MODES.map((value) => ({ value, label: t(`platform.censor.${value}` as const) })));
</script>

<div class="flex items-center gap-2 w-64 max-w-full">
  <i class="{censor.mode === 'off' ? 'icon-eye' : 'icon-eye-off'} text-[15px] shrink-0 text-[var(--text-tertiary)]" aria-hidden="true"></i>
  <div class="min-w-0 flex-1"><Select bind:value={censor.mode} {options} ariaLabel={t('platform.censor.label')} /></div>
</div>
