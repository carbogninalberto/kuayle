import { agentInfo } from '$lib/features/agents/agents';
import { nodeTypeLabel } from '$lib/features/workflows/labels';
import type { TimelineStep } from './agent-timeline';

export function stepTitle(step: Pick<TimelineStep, 'harness'>): string {
	return step.harness ? agentInfo(step.harness).name : nodeTypeLabel('agent');
}
