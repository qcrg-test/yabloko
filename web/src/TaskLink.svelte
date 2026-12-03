<script lang="ts">
  import type { Snippet } from 'svelte';

  let { href, id, class: classes = '', children }: {
    href: string; id?: string; class?: string; children: Snippet;
  } = $props();
</script>

<a {href} {id} class="card task-link {classes}">{@render children()}</a>
