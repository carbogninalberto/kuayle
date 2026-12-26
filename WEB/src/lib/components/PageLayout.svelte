<script lang="ts">
	import Nav from '$lib/components/Nav.svelte';
	import Footer from '$lib/components/Footer.svelte';
	import Breadcrumbs from '$lib/components/Breadcrumbs.svelte';
	import HubLinks from '$lib/components/HubLinks.svelte';
	import CtaSection from '$lib/components/CtaSection.svelte';
	import Seo from '$lib/components/Seo.svelte';
	import Check from '@lucide/svelte/icons/check';
	import { url, type PageMeta } from '$lib/config/site';
	import { webPageLd, type Crumb } from '$lib/data/routes';
	import { reveal } from '$lib/actions/reveal';
	import type { Snippet } from 'svelte';

	interface Section {
		heading: string;
		body: string;
		list?: string[];
		code?: { label: string; file?: string; text: string }[];
		links?: { label: string; href: string }[];
	}

	interface HubLink {
		slug: string;
		label: string;
		href: string;
		description?: string;
	}

	let {
		meta,
		heading,
		intro,
		sections,
		footnotes,
		breadcrumbs,
		hubLinks,
		hubTitle,
		currentSlug,
		relatedLinks,
		children
	}: {
		meta: PageMeta;
		heading: string;
		intro: string;
		sections: Section[];
		footnotes?: string;
		breadcrumbs: Crumb[];
		hubLinks: HubLink[];
		hubTitle: string;
		currentSlug: string;
		relatedLinks?: HubLink[];
		children?: Snippet;
	} = $props();

	const jsonLd = $derived(
		webPageLd(meta.title, meta.description, meta.canonical ?? url('/'), breadcrumbs, meta.modifiedAt)
	);
</script>

<Seo meta={{ ...meta, jsonLd }} />

<Nav />

<main id="main" tabindex="-1" class="outline-none mx-auto max-w-6xl px-6 pt-28 pb-20">
	<!-- Breadcrumbs -->
	<div class="mb-8">
		<Breadcrumbs {breadcrumbs} />
	</div>

	<div class="grid gap-10 lg:grid-cols-[1fr_260px]">
		<!-- Main content -->
		<article class="min-w-0 [overflow-wrap:anywhere]">
			<div use:reveal>
				<h1 class="text-4xl font-bold tracking-tight sm:text-5xl">
					<span class="gradient-text">{heading}</span>
				</h1>
				<p class="mt-4 text-lg leading-relaxed text-muted-foreground">{intro}</p>
			</div>

			<div class="mt-12 space-y-14">
				{#each sections as section, i}
					<section use:reveal={{ delay: i * 50 }}>
						<h2 class="flex items-center gap-3 text-2xl font-semibold tracking-tight">
							<span class="h-px w-6 bg-brand-400/60"></span>
							{section.heading}
						</h2>
						{#if section.body}
							<p class="mt-3 leading-relaxed text-muted-foreground">{section.body}</p>
						{/if}
						{#if section.list && section.list.length > 0}
							<ul class="mt-4 space-y-2.5 text-sm text-muted-foreground">
								{#each section.list as item}
									<li class="flex items-start gap-2.5">
										<Check class="mt-0.5 size-4 shrink-0 text-brand-300" />
										<span>{item}</span>
									</li>
								{/each}
							</ul>
						{/if}
						{#if section.code && section.code.length > 0}
							<div class="mt-5 space-y-4">
								{#each section.code as snippet}
									<figure>
										<figcaption class="mb-1.5 flex flex-wrap items-baseline gap-x-2 text-xs text-muted-foreground">
											<span class="font-medium text-foreground">{snippet.label}</span>
											{#if snippet.file}<code class="font-mono">{snippet.file}</code>{/if}
										</figcaption>
										<!-- Scrollable code must be reachable by keyboard. -->
										<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
										<pre class="overflow-x-auto rounded-lg border border-border bg-muted/40 p-4 font-mono text-xs leading-relaxed" tabindex="0"><code>{snippet.text}</code></pre>
									</figure>
								{/each}
							</div>
						{/if}
						{#if section.links && section.links.length > 0}
							<ul class="mt-4 space-y-2 text-sm">
								{#each section.links as link}
									<li>
										<a
											class="text-brand-300 underline-offset-4 hover:underline"
											href={link.href}
											target={link.href.startsWith('/') ? undefined : '_blank'}
											rel={link.href.startsWith('/') ? undefined : 'noopener noreferrer'}>{link.label}</a
										>
									</li>
								{/each}
							</ul>
						{/if}
					</section>
				{/each}
			</div>

			{#if children}
				<div class="mt-14">{@render children()}</div>
			{/if}

			{#if footnotes}
				<aside class="mt-12 rounded-lg border border-white/5 bg-white/[0.02] p-4 text-xs text-muted-foreground">
					{footnotes}
				</aside>
			{/if}

			<CtaSection />
		</article>

		<!-- Sidebar -->
		<aside class="space-y-6" use:reveal={{ delay: 100 }}>
			<HubLinks links={hubLinks} {currentSlug} title={hubTitle} />

			{#if relatedLinks && relatedLinks.length > 0}
				<HubLinks links={relatedLinks} title="Related pages" />
			{/if}
		</aside>
	</div>
</main>

<Footer />
