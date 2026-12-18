export type ProviderKind = 'openai_compatible' | 'anthropic';

export const DEFAULT_CACHE_AFFINITY_SECONDS = 600;
export const ANTHROPIC_CACHE_AFFINITY_SECONDS = 300;

// Canonical thinking levels, weakest first; the same order the backend keeps.
export const THINKING_LEVELS = [
	'none',
	'minimal',
	'low',
	'medium',
	'high',
	'xhigh',
	'max'
] as const;
export type ThinkingLevelName = (typeof THINKING_LEVELS)[number];

export interface ThinkingLevel {
	level: ThinkingLevelName;
	params: string;
}

// DeepSeek style: thinking off by field, the rest by reasoning_effort.
export const DEEPSEEK_THINKING: ThinkingLevel[] = [
	{ level: 'none', params: '{"thinking":{"type":"disabled"}}' },
	{ level: 'low', params: '{"reasoning_effort":"low"}' },
	{ level: 'high', params: '{"reasoning_effort":"high"}' },
	{ level: 'max', params: '{"reasoning_effort":"max"}' }
];
