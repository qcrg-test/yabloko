<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import { verificationTone } from './verificationTone';

  let { name, result, outcome, score, scoreLabel = 'Оценка', duration, summary, title, facts, details, calls = [] }: {
    name: string; result: string; outcome?: string; score?: number | null; scoreLabel?: string;
    duration?: number; summary?: string; title?: string; facts?: Snippet; details?: Snippet;
    calls?: { tool: string; evidence: string }[];
  } = $props();

  const scoreFormat = new Intl.NumberFormat('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 3 });
  const timeFormat = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 });
</script>

<section class="agent inset">
  <h4><Icon name="sparkles" size={16} />{name}</h4>
  <span class="badge {verificationTone(outcome)}">{result}</span>
  {#if score != null || duration !== undefined || facts}
    <dl class="facts">
      {#if score != null}<dt>{scoreLabel}</dt><dd>{scoreFormat.format(score)}</dd>{/if}
      {#if duration !== undefined}<dt>Время выполнения</dt><dd>{timeFormat.format(duration / 1000)} с</dd>{/if}
      {#if facts}{@render facts()}{/if}
    </dl>
  {/if}
  {#if summary}<p>{summary}</p>{/if}
  {#if details}
    <details>
      <summary>{title ?? 'Подробности проверки'}</summary>
      {@render details()}
    </details>
  {/if}
  {#if calls.length}
    <details>
      <summary>Вызовы инструментов ({calls.length})</summary>
      <ol>{#each calls as call}<li>{call.tool}{#if call.evidence} · {call.evidence}{/if}</li>{/each}</ol>
    </details>
  {/if}
</section>

<style>
  .agent { align-self: start; margin: 0; min-width: 0; overflow-wrap: anywhere; }
  h4 { display: flex; align-items: center; gap: .45rem; }
  .facts { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 4px 10px; font-size: .86rem; }
  .facts :global(dt) { color: var(--muted); }
  .facts :global(dd) { margin: 0; font-weight: 650; min-width: 0; }
  details + details { margin-top: .5rem; }
</style>
