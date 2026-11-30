<script lang="ts">
	import { MessageCircleWarning, NotebookPen, ScrollText, SearchCheck } from '@lucide/svelte';
	import * as Collapsible from '$lib/components/ui/collapsible/index.js';
	import * as Tooltip from '$lib/components/ui/tooltip/index.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import AgentLogo from '$lib/features/agents/AgentLogo.svelte';
	import { agentInfo } from '$lib/features/agents/agents';
	import type { ConversationState } from './conversation-state.svelte';
	import AgentStepRun from './AgentStepRun.svelte';
	import RunPrompt from './RunPrompt.svelte';
	import TurnLine from './TurnLine.svelte';
	import { stepDuration, type TimelineStep } from './agent-timeline';
	import { firstLine, workTokens } from './thread-rows';
	import { stepTitle } from './step-labels';
	import type { Conversation } from './agent-conversation';
	import { formatDuration } from './shell-rules';
	import { getLocale, m } from '$lib/features/i18n/messages';

	// Each attempt opens from its timeline entry to its prompt, messages and trace.
	let {
		chat,
		step,
		open = $bindable(false),
		now,
		conversation,
		promptable = false,
		missed
	}: {
		chat: ConversationState;
		step: TimelineStep;
		open?: boolean;
		// The current time, ticking while a step runs.
		now: number;
		// What was said to the agent and what it answered, by run.
		conversation?: Conversation;
		// The reader may open the prompt the step's agent received.
		promptable?: boolean;
		// The runs that ended without updating the task's notebook.
		missed?: Set<string>;
	} = $props();

	const harness = $derived(step.harness ? agentInfo(step.harness).name : '');
	const title = $derived(stepTitle(step));
	const ms = $derived(stepDuration(step, now));
	// A step passed through at once (start, end) has no time worth showing.
	const time = $derived(ms === undefined || ms < 1000 ? '' : formatDuration(ms));
	const started = $derived(
		new Date(step.startedAt).toLocaleString(getLocale(), { dateStyle: 'medium', timeStyle: 'short' })
	);
	const running = $derived(step.current && step.status === 'running');
	// The task is still on this step: its newest run may not be recorded yet.
	const pending = $derived(step.current && (step.status === 'running' || step.status === 'waiting'));
	// Which harness ran and when it started are not on the line: they are
	// read out with it, and shown on hover or keyboard focus.
	const aside = $derived(harness ? `${harness} · ${started}` : started);
	// A run of this step ended without replying to a message.
	const run = $derived(step.runs[0]);
	const unanswered = $derived(conversation?.unanswered.has(run.id));
	// A run of this step ended without updating the task's notebook.
	const unrecorded = $derived(missed?.has(run.id));
	// The prompt the step's agent received opens from the opened step, so a
	// closed line stays one control. A run the task was only just given has
	// no prompt recorded yet.
	const prompted = $derived(run.status !== 'queued');
	let prompt = $state(false);
	const summary = $derived(firstLine(run.summary));
	const tokens = $derived(workTokens(step.runs));
</script>

<!-- Which harness ran it and when are read out with the line, shown on hover or focus. -->
{#snippet spoken()}<span class="sr-only">{aside}</span>{/snippet}

<section
	id={step.anchor}
	aria-label={title}
	class="min-w-0 scroll-mt-14"
	data-step="agent"
	data-status={step.status}
>
	<Collapsible.Root bind:open>
		<Tooltip.Provider delayDuration={500}>
			<Tooltip.Root>
				<Tooltip.Trigger>
					{#snippet child({ props })}
						<Collapsible.Trigger
							{...props}
							class="group flex w-full min-w-0 cursor-pointer items-center gap-2.5 rounded-md py-1.5 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
						>
							<TurnLine
								role={title}
								{summary}
								duration={time}
								startedAt={step.startedAt}
								{tokens}
								status={step.status}
								marks={spoken}
							/>
						</Collapsible.Trigger>
					{/snippet}
				</Tooltip.Trigger>
				<Tooltip.Content side="top" align="end">{aside}</Tooltip.Content>
			</Tooltip.Root>
		</Tooltip.Provider>
		<Collapsible.Content>
			{#if open}<div class="ml-2.5 flex min-w-0 flex-col gap-4 border-l py-3 pl-4 sm:pl-5">
					<!-- Who ran it and what went wrong besides its status: inside, so the line stays quiet. -->
					<p
						class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 text-xs text-muted-foreground"
						data-testid="step-details"
					>
						{#if step.harness}<AgentLogo agent={step.harness} size="sm" class="size-4" /><span>{harness}</span
							>{:else}<SearchCheck size={13} aria-hidden="true" />{/if}
						{#if step.model}<span class="min-w-0 truncate">· {step.model}</span>{/if}
						<time datetime={step.startedAt}>· {started}</time>
						{#if unanswered}<span class="inline-flex items-center gap-1 text-[var(--status-warning)]" data-flag="reply"
								><MessageCircleWarning size={13} aria-hidden="true" />{m['tasks.live_state_unanswered']()}</span
							>{/if}
						{#if unrecorded}<span
								class="inline-flex items-center gap-1 text-[var(--status-warning)]"
								data-flag="notebook"><NotebookPen size={13} aria-hidden="true" />{m['notebook.missed']()}</span
							>{/if}
					</p>
					{#if promptable && prompted}<Button
							variant="ghost"
							size="xs"
							class="-my-1 -ml-2 self-start text-muted-foreground"
							aria-label="{m['tasks.transcript_from_you']()} · {title}"
							aria-haspopup="dialog"
							onclick={() => (prompt = true)}><ScrollText />{m['tasks.transcript_from_you']()}</Button
						>{/if}
					<AgentStepRun {chat} {run} active={running} {pending} messages={conversation?.byRun.get(run.id)} />
				</div>{/if}
		</Collapsible.Content>
	</Collapsible.Root>
	{#if prompt}<RunPrompt slug={chat.slug} {run} {title} onclose={() => (prompt = false)} />{/if}
</section>
