<script lang="ts">
  let { label, value, min = 0, step = 0.001, percent = false, disabled = false, onvalue }: {
    label: string;
    value: number;
    step?: number;
    min?: number;
    percent?: boolean;
    disabled?: boolean;
    onvalue: (value: number) => void;
  } = $props();

  const ratioFormat = new Intl.NumberFormat('ru-RU', { minimumFractionDigits: 3, maximumFractionDigits: 6 });
  const percentFormat = new Intl.NumberFormat('ru-RU', { style: 'percent', maximumFractionDigits: 6 });
  const formatted = $derived((percent ? percentFormat : ratioFormat).format(value));
</script>

<label class="slider">
  <span class="caption"><span>{label}</span><span class="badge" aria-hidden="true">{formatted}</span></span>
  <input type="range" {min} max="1" {step} {value} {disabled} aria-valuetext={formatted}
    oninput={(e) => onvalue(e.currentTarget.valueAsNumber)} />
</label>

<style>
  .caption { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
  .badge { font-variant-numeric: tabular-nums; white-space: nowrap; }
  input { width: 100%; min-height: 36px; margin: 0; padding: 0; border: 0; background: transparent; accent-color: var(--primary); }
  input:not(:disabled) { cursor: pointer; }
</style>
