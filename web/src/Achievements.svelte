<script lang="ts">
  import type { Stats } from './Contribution.svelte';
  import Icon from './Icon.svelte';
  let { items }: { items: Stats['achievements'] } = $props();
</script>

<section class="card-grid" aria-label="Достижения за подтверждённый вклад">
  {#each items as item (item.id)}
    <article>
      <div class="card-top">
        <span class="brand-icon"><Icon name={item.earned ? 'check' : 'rank'} /></span>
        <span class="badge {item.earned ? 'success' : ''}">{item.earned ? 'Получено' : 'В процессе'}</span>
      </div>
      <h2>{item.title}</h2>
      <p class="subtle">{item.target}</p>
    </article>
  {/each}
</section>
