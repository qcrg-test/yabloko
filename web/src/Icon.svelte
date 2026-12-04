<script lang="ts">
  export type IconName = 'heart' | 'home' | 'grid' | 'gift' | 'user' | 'list' | 'plus' | 'check' | 'check-circle' | 'settings' | 'pin' | 'rank' | 'news' | 'calendar' | 'bell' | 'arrow-left' | 'ellipsis' | 'sparkles';
  let { name, size = 20 }: { name: IconName; size?: number } = $props();
  const paths: Record<IconName, string> = {
    'arrow-left': 'm12 19-7-7 7-7M19 12H5',
    ellipsis: 'M12 12h.01M5 12h.01M19 12h.01',
    sparkles: 'M9 2l1.9 5.1L16 9l-5.1 1.9L9 16l-1.9-5.1L2 9l5.1-1.9L9 2zM19 13v8m-4-4h8M18 3v4m-2-2h4',
    heart: 'M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1.1-1.1a5.5 5.5 0 0 0-7.8 7.8l1.1 1L12 21l7.8-7.6 1-1a5.5 5.5 0 0 0 0-7.8Z',
    home: 'm3 9 9-7 9 7v11a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1zM9 21v-8h6v8',
    grid: 'M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z',
    gift: 'M3 8h18v4H3zM5 12v9h14v-9M12 8v13M12 8H8.5A2.5 2.5 0 1 1 11 5.5zM12 8h3.5A2.5 2.5 0 1 0 13 5.5z',
    user: 'M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
    list: 'M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01',
    plus: 'M12 5v14M5 12h14',
    check: 'm5 12 4 4L19 6',
    'check-circle': 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0Zm-13 0 2 2 4-4',
    settings: 'M4 7h16M4 17h16M8 4v6M16 14v6',
    pin: 'M20 10c0 5-8 11-8 11s-8-6-8-11a8 8 0 1 1 16 0ZM15 10a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z',
    rank: 'M4 12h5v9H4zM9 5h6v16H9zM15 9h5v12h-5z',
    calendar: 'M4 5h16v16H4zM4 10h16M8 3v4M16 3v4M8 15h2M14 15h2',
    bell: 'M6 17v-6a6 6 0 1 1 12 0v6l2 2H4l2-2ZM10 22h4',
    news: 'M4 4h16v16H4zM8 8h8M8 12h8M8 16h4',
  };
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor"
  stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <path d={paths[name]} />
</svg>
