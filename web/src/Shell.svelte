<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon, { type IconName } from './Icon.svelte';

  type Nav = { id: string; label: string; icon: IconName };
  let { role, page, busy, nav, navigate, accounts, children }: {
    role?: string; page: string; busy: boolean; nav: Nav[]; navigate: (page: string) => void; accounts: Snippet; children: Snippet;
  } = $props();
  const roleLabels: Record<string, string> = { organizer: 'Организатор', moderator: 'Модератор' };
  const cabinet = $derived(role === 'organizer' || role === 'moderator');
</script>

{#snippet brand(title: string)}
  <div class="brand">
    <span class="brand-icon"><Icon name="heart" size={19} /></span>
    <div><small>Моя Казань</small><strong>{title}</strong></div>
  </div>
{/snippet}

{#snippet navigation()}
  <nav aria-label="Основная навигация" class="screen-nav">
    {#each nav as link (link.id)}
      <button disabled={busy} onclick={() => navigate(link.id)} aria-current={page === link.id ? 'page' : undefined}>
        <Icon name={link.icon} size={19} /><span>{link.label}</span>
      </button>
    {/each}
  </nav>
{/snippet}

<div class:cabinet class:resident={role === 'resident'} class="shell">
  <a class="skip-link" href="#content" onclick={(event) => {
    event.preventDefault();
    document.getElementById('content')?.focus();
  }}>Перейти к содержимому</a>
  {#if cabinet}
    <aside class="sidebar">
      {@render brand(roleLabels[role ?? ''])}
      {@render navigation()}
    </aside>
  {/if}
  <div class="workspace">
    <header class="topbar">
      {#if cabinet}
        <p class="cabinet-title">Город говорит спасибо</p>
      {:else}
        {@render brand('Город говорит спасибо')}
      {/if}
      {#if role === 'resident'}<div class="resident-nav">{@render navigation()}</div>{/if}
      <div class="topbar-actions">{@render accounts()}</div>
    </header>
    <main id="content" tabindex="-1">{@render children()}</main>
  </div>
</div>
