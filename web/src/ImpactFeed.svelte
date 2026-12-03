<script lang="ts" module>
  export type ImpactReaction = { thanks: number; thanked: boolean };
  export type ImpactPost = ImpactReaction & {
    id: number; title: string; category: string; organization: string; district?: string; created_at: number;
    description: string; gratitude: string; metrics: { label: string; value: number; unit: string }[];
    participants: number; time_seconds: number; photo_ids: number[]; demo?: boolean;
  };
  export type Feed = { posts: ImpactPost[]; next_before?: number; summary?: {posts: number; participants: number; time_seconds: number}; categories?: string[] };
</script>

<script lang="ts">
  import Icon from './Icon.svelte';
  import { formatDuration } from './Contribution.svelte';
  let { feed, busy, react, loadNext }: {
    feed?: Feed; busy: boolean; react: (post: ImpactPost) => void; loadNext: () => void;
  } = $props();
  const numberFormat = new Intl.NumberFormat('ru-RU');
  const dateFormat = new Intl.DateTimeFormat('ru-RU', { dateStyle: 'long', timeZone: 'Europe/Moscow' });
</script>

{#if feed}
  <section class="feed stack" aria-label="Итоги городских заданий">
    {#each feed.posts as post (post.id)}
      <article class="impact-card">
        <div class="card-top">
          <div class="actions"><span class="badge teal">{post.category}</span>{#if post.demo}<span class="badge">Демо</span>{/if}</div>
          <time class="subtle" datetime={new Date(post.created_at * 1000).toISOString()}>{dateFormat.format(post.created_at * 1000)}</time>
        </div>
        <h2>{post.title}</h2>
        {#if post.organization || post.district}<p class="metadata">{[post.organization, post.district && `${post.district} район`].filter(Boolean).join(' · ')}</p>{/if}
        <p class="multiline">{post.description}</p>
        {#if post.photo_ids.length}
          <div class="impact-photos" class:single={post.photo_ids.length === 1}>
            {#each post.photo_ids as id, i (id)}
              <a href={`/api/v1/impact/photos/${id}`} target="_blank" rel="noreferrer">
                <img loading="lazy" src={`/api/v1/impact/photos/${id}`} alt={post.demo ? `Иллюстрация · ${post.title}` : `Фото результата ${i + 1} · ${post.title}`} />
              </a>
            {/each}
          </div>
        {/if}
        <dl class="confirmed inset" aria-label="Подтверждённые системой показатели">
          <div><dt>Подтверждённых участников</dt><dd>{numberFormat.format(post.participants)}</dd></div>
          <div><dt>Подтверждённое время</dt><dd>{formatDuration(post.time_seconds)}</dd></div>
        </dl>
        <h3>По данным организатора</h3>
        <dl class="reported">
          {#each post.metrics as metric}
            <div><dt>{metric.label}</dt><dd>{numberFormat.format(metric.value)} {metric.unit}</dd></div>
          {/each}
        </dl>
        <p class="gratitude multiline">{post.gratitude}</p>
        <div class="card-actions">
          <button class="thank-button" aria-label="Спасибо" aria-pressed={post.thanked} disabled={busy} onclick={() => react(post)}>
            <Icon name="heart" size={17} /> Спасибо <span>{numberFormat.format(post.thanks)}</span>
          </button>
        </div>
      </article>
    {:else}
      <p class="inset">Организаторы ещё не опубликовали итоги заданий.</p>
    {/each}
    {#if feed.next_before}
      <div><button disabled={busy} onclick={loadNext}>Показать ещё</button></div>
    {/if}
  </section>
{/if}

<style>
  .feed { max-width: 860px; }
  .single img { aspect-ratio: 2.45; }
  time { font-size: .82rem; }
  .impact-photos { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 140px), 1fr)); gap: 8px; }
  .impact-photos img { display: block; width: 100%; aspect-ratio: 1.65; border-radius: var(--radius); }
  .confirmed, .reported { display: flex; flex-wrap: wrap; column-gap: 22px; row-gap: 10px; }
  .confirmed { background: var(--success-bg); color: var(--success-ink); }
  .confirmed dt, .reported dt { font-size: .82rem; overflow-wrap: anywhere; }
  .confirmed dd, .reported dd { margin: 0; font-size: 1.05rem; font-weight: 700; }
  .thank-button { display: inline-flex; gap: 6px; align-items: center; }
  .multiline { white-space: pre-line; }
  .gratitude { color: var(--teal-ink); font-weight: 650; }
</style>
