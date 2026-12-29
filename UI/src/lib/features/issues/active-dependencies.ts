import type { IssueSummary } from '$lib/types/issue';

function isOpen(issue: IssueSummary) {
	const category = issue.status_info?.category;
	return category
		? category !== 'completed' && category !== 'cancelled'
		: issue.status !== 'done' && issue.status !== 'cancelled';
}

// Both endpoints must be open. A loaded row can change after the server
// embedded its snapshot in the other row (including on undo or reopen).
export function activeDependencies(
	issue: IssueSummary,
	links: IssueSummary[] | undefined,
	current: ReadonlyMap<string, IssueSummary>
): IssueSummary[] {
	if (!links || !isOpen(issue)) return [];
	return links.map((link) => current.get(link.id) ?? link).filter(isOpen);
}
