<script lang="ts">
	import { untrack } from 'svelte';
	import { ChevronRight, RotateCw } from '@lucide/svelte';
	import { page } from '$app/state';
	import { Button } from '$lib/components/ui/button/index.js';
	import * as Tooltip from '$lib/components/ui/tooltip/index.js';
	import type { AgentTask } from '$lib/api/agent-tasks';
	import type { ConversationState } from './conversation-state.svelte';
	import StepStatus from './StepStatus.svelte';
	import { stepDuration } from './agent-timeline';
	import { stepTitle } from './step-labels';
	import { taskLabel } from './task-labels';
	import { compactPath, pathDuration, pathTime, taskPath, type PathStep } from './task-path';
	import { useTaskRun } from './task-run.svelte';
	import { getLocale, m } from '$lib/features/i18n/messages';

	// The compact path shows the last outcome and current attempt. Each links to its transcript.
	let {
		chat,
		task,
		saysReason = $bindable(false)
	}: {
		chat: ConversationState;
		task: AgentTask;
		// The path shows the task's reason itself (why it waits or stopped).
		saysReason?: boolean;
	} = $props();

	const run = useTaskRun(
		untrack(() => chat),
		() => task,
		{ history: untrack(() => !task.workflow_version_id || task.kind === 'review') }
	);
	const entries = $derived(
		taskPath(run.steps, {
			task,
			transitions: run.transitions
		})
	);
	const compact = $derived(compactPath(entries));
	let full = $state(false);
	const shown = $derived(full ? entries : compact);
	let opened = $state<Record<string, boolean>>({});

	const note = (entry: PathStep) => entry.stopped ?? entry.wait?.text ?? '';
	$effect(() => {
		saysReason = shown.some((entry) => !!note(entry));
	});
	// Durations of running steps tick.
	let now = $state(Date.now());
	// What counts as today is asked again whenever the path changes.
	$effect(() => {
		void entries;
		now = Date.now();
	});
	const ticking = $derived(run.steps.some((step) => step.status === 'running'));
	$effect(() => {
		if (!ticking) return;
		now = Date.now();
		const timer = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(timer);
	});
	const short = (at: string) => pathTime(at, now, getLocale());
	const absolute = (at: string) =>
		new Date(at).toLocaleString(getLocale(), { dateStyle: 'medium', timeStyle: 'short' });
	const duration = (entry: PathStep) => {
		const ms = stepDuration(entry.step, now);
		// A step passed through at once has no time worth showing.
		return ms === undefined || ms < 1000 ? '' : pathDuration(ms);
	};
	// The step's section in the task's agent view.
	const href = (anchor: string) => {
		const url = new URL(page.url.href);
		url.searchParams.set('agent', task.id);
		url.searchParams.delete('task');
		return `${url.pathname}${url.search}#${anchor}`;
	};
	const focus = 'outline-none focus-visible:ring-2 focus-visible:ring-ring/50';
</script>

{#if shown.length}
	<!-- Wide enough, a step is one line with its time at the end; narrower, the time goes under its name. -->
	<div class="@container min-w-0" data-testid="task-path">
		<Tooltip.Provider delayDuration={300}>
			<ol aria-label={m['workflows.task.path']()} class="min-w-0">
				{#each shown as entry, index (entry.key)}
					{@const last = index === shown.length - 1}
					{@const step = entry.step}
					{@const took = duration(entry)}
					{@const said = note(entry)}
					<li
						class="relative min-w-0 pl-6 {last ? '' : 'pb-2'}"
						data-entry="step"
						aria-current={entry.step.current ? 'step' : undefined}
					>
						<!-- The line the steps sit on, from the first to the last. -->
						{#if shown.length > 1}<span
								aria-hidden="true"
								class="absolute left-[7px] w-px bg-border {index === 0 ? 'top-2.5' : 'top-0'} {last
									? 'h-2.5'
									: 'bottom-0'}"
							></span>{/if}

						<span class="absolute top-[2.5px] left-0 inline-flex rounded-full bg-background"
							><StepStatus status={step.status} /></span
						>
						<div class="flex min-w-0 items-start gap-1">
							<Tooltip.Root>
								<Tooltip.Trigger>
									{#snippet child({ props })}
										<!-- The trigger's props are a button's; a link takes neither its type nor disabled. -->
										{@const { type: _type, disabled: _disabled, ...link } = props}
										<a
											{...link}
											href={href(entry.key)}
											class="group flex min-w-0 flex-1 flex-col rounded-sm text-[13px] leading-5 @sm:flex-row @sm:items-baseline @sm:gap-2 {focus}"
										>
											<span class="flex min-w-0 items-baseline gap-1.5"
												><span class="min-w-0 truncate"
													><span class="font-medium underline-offset-2 group-hover:underline">{stepTitle(step)}</span
													></span
												>{#if step.visit > 1}<span class="shrink-0 text-xs text-muted-foreground tabular-nums"
														>×{step.visit}</span
													>{/if}</span
											>
											<span class="shrink-0 text-xs leading-4 text-muted-foreground tabular-nums @sm:ml-auto"
												><time datetime={step.startedAt}>{short(step.startedAt)}</time>{took ? ` · ${took}` : ''}</span
											>
											<span class="sr-only">{absolute(step.startedAt)}</span>
										</a>
									{/snippet}
								</Tooltip.Trigger>
								<!-- The whole name too: the row may have had to cut it. -->
								<Tooltip.Content side="top" align="start" class="max-w-64"
									><span class="block font-medium">{stepTitle(step)}</span>{absolute(
										step.startedAt
									)}</Tooltip.Content
								>
							</Tooltip.Root>
							{#if entry.changes.length}<Button
									variant="plain"
									class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground/70 transition-colors hover:bg-muted hover:text-foreground {focus}"
									aria-expanded={!!opened[entry.key]}
									aria-label={m['tasks.path.details']({ step: stepTitle(step) })}
									onclick={() => (opened[entry.key] = !opened[entry.key])}
									><ChevronRight
										size={13}
										class="transition-transform motion-reduce:transition-none {opened[entry.key] ? 'rotate-90' : ''}"
									/></Button
								>{:else}<span class="size-5 shrink-0"></span>{/if}
						</div>
						{#if said}<p
								class="mr-6 text-xs leading-4 break-words {entry.stopped
									? 'text-[var(--status-error)]'
									: 'text-muted-foreground'} {opened[entry.key] || (step.current && task.state === 'waiting_for_disk')
									? ''
									: 'line-clamp-3'}"
								data-testid="task-path-note"
							>
								{said}
							</p>{/if}
						{#if opened[entry.key]}
							<div
								class="mt-0.5 mr-6 space-y-0.5 text-xs leading-4 text-muted-foreground"
								data-testid="task-path-detail"
							>
								{#each entry.changes as change, at (at)}
									<p class="flex min-w-0 items-baseline gap-1.5">
										<span class="min-w-0 break-words"
											><span class="text-foreground">{taskLabel(change.state as AgentTask['state'])}</span
											>{#if change.reason}{` · ${change.reason}`}{/if}</span
										>
										<Tooltip.Root>
											<Tooltip.Trigger class="ml-auto shrink-0 cursor-default rounded-sm tabular-nums {focus}"
												><time datetime={change.at}>{short(change.at)}</time><span class="sr-only"
													>{absolute(change.at)}</span
												></Tooltip.Trigger
											>
											<Tooltip.Content side="top" align="end">{absolute(change.at)}</Tooltip.Content>
										</Tooltip.Root>
									</p>
								{/each}
							</div>
						{/if}
					</li>
				{/each}
			</ol>
		</Tooltip.Provider>
		{#if entries.length > compact.length}<Button
				variant="plain"
				class="mt-2 ml-6 inline-flex cursor-pointer items-center gap-1 rounded-sm text-xs text-muted-foreground transition-colors hover:text-foreground {focus}"
				aria-expanded={full}
				onclick={() => (full = !full)}
				><ChevronRight
					size={12}
					aria-hidden="true"
					class="transition-transform motion-reduce:transition-none {full ? 'rotate-90' : ''}"
				/>{m['tasks.path.full']()}</Button
			>{/if}
	</div>
{/if}
<!-- What the task did could not be read, also when tried again: one quiet control reads it again. -->
{#if run.failed}<Button
		variant="ghost"
		size="icon-xs"
		class="text-muted-foreground hover:text-foreground"
		aria-label={m['assistant.retry']()}
		title={m['assistant.retry']()}
		onclick={() => void run.load()}><RotateCw /></Button
	>{/if}
