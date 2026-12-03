<script lang="ts">
  import type { Stats } from './Contribution.svelte';
  import Icon from './Icon.svelte';
  let { items }: { items: Stats['achievements'] } = $props();
  const groups = [{ title: 'Полученные', earned: true }, { title: 'В процессе', earned: false }];
</script>

{#each groups as group (group.earned)}
  <section>
    <h2>{group.title}</h2>
    <div class="card-grid">
      {#each items.filter((item) => item.earned === group.earned) as item (item.id)}
        <article class="achievement" class:earned={item.earned}>
          <span class="medal"><Icon name={item.earned ? 'check' : 'rank'} /></span>
          <div><h3>{item.title}</h3><p class="subtle">{item.target}</p></div>
        </article>
      {:else}
        <p class="inset">{group.earned ? 'Полученных достижений пока нет.' : 'Все достижения получены.'}</p>
      {/each}
    </div>
  </section>
{/each}

<style>
  .achievement { display: flex; gap: 12px; align-items: start; }
  .achievement p { margin-bottom: 0; }
  .medal { display: grid; place-items: center; background: var(--inset); color: var(--muted); width: 42px; height: 42px; border-radius: 50%; flex: none; }
  .earned .medal { background: var(--success-bg); color: var(--success-ink); }
</style>
