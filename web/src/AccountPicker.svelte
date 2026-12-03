<script lang="ts" module>
  export type Account = { id: number; name: string; district?: string; organization?: string; role: 'resident' | 'organizer' | 'moderator' };
</script>

<script lang="ts">
  let { accounts, current, busy, choose }: { accounts: Account[]; current?: number; busy: boolean; choose: (id: number) => void } = $props();
  let query = $state('');
  const groups = [
    { role: 'resident', heading: 'Жители', caption: 'Житель' },
    { role: 'organizer', heading: 'Организаторы', caption: 'Организатор' },
    { role: 'moderator', heading: 'Модераторы', caption: 'Модератор' },
  ] as const;
  const filtered = $derived(accounts.filter((account) =>
    `${account.name} ${account.district ?? ''} ${account.organization ?? ''}`.toLocaleLowerCase('ru-RU').includes(query.trim().toLocaleLowerCase('ru-RU'))));
</script>

<div class="account-picker">
  <label>Поиск по имени, району или организации
    <input type="search" bind:value={query} placeholder="Найти аккаунт" />
  </label>
  {#each groups as group (group.role)}
    {@const shown = filtered.filter((account) => account.role === group.role)}
    {#if shown.length}
      <section>
        <h2>{group.heading} ({shown.length})</h2>
        <ul class="panel">
          {#each shown as account (account.id)}
            <li>
              <button onclick={() => choose(account.id)} disabled={busy} aria-current={current === account.id ? 'true' : undefined}>
                <span class="avatar" aria-hidden="true">{account.name.split(/\s+/).slice(0, 2).map((part) => part[0]).join('')}</span>
                <span class="person"><strong>{account.name}</strong>
                  <small>{group.caption}{account.district ? ` · ${account.district} район` : account.organization ? ` · ${account.organization}` : ''}</small>
                </span>
                {#if current === account.id}<span class="badge info">Текущий</span>{/if}
              </button>
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {/each}
  {#if !filtered.length}<p class="inset">Подходящих аккаунтов нет.</p>{/if}
</div>

<style>
  .account-picker { max-width: 700px; }
  h2 { font-size: .95rem; color: var(--muted); }
  ul { padding: 0; overflow: hidden; list-style: none; }
  li + li { border-top: 1px solid var(--line-soft); }
  li button { width: 100%; display: flex; align-items: center; gap: 12px; text-align: left; border: 0; border-radius: 0; padding: 10px 12px; }
  button[aria-current='true'] { background: var(--inset); }
  .avatar { display: grid; place-items: center; flex: none; width: 36px; height: 36px; background: var(--inset); color: var(--primary); border-radius: 50%; }
  .person { display: grid; flex: 1; min-width: 0; }
  small { font-weight: 400; color: var(--muted); }
</style>
