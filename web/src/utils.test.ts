import { describe, expect, it } from 'vitest';
import { formatTokens } from './utils';

describe('formatTokens', () => {
	it('compacts to K/M/B and handles rounding rollover', () => {
		expect(
			[null, 0, 999, 1000, 1234, 999_950, 1_500_000, 2_300_000_000, 999_999_999].map(formatTokens)
		).toEqual(['-', '0', '999', '1K', '1.2K', '1M', '1.5M', '2.3B', '1B']);
	});
});
