import { describe, expect, it, vi } from 'vitest';
import { baseUrls, copyText, curlExample } from './connect';

describe('connect helpers', () => {
	it('builds openai url with /v1 and anthropic url as bare origin', () => {
		expect(baseUrls('https://p.example')).toEqual({
			openai: 'https://p.example/v1',
			anthropic: 'https://p.example'
		});
	});

	it('curl targets chat completions with placeholders or the given key', () => {
		expect(curlExample('https://p.example')).toContain('https://p.example/v1/chat/completions');
		expect(curlExample('https://p.example')).toContain('Bearer <proxy-key>');
		expect(curlExample('https://p.example', 'sk-1')).toContain('Bearer sk-1');
	});

	it('copyText writes text and reports failure without throwing', async () => {
		const writeText = vi.fn(() => Promise.resolve());
		expect(await copyText({ writeText }, 'x')).toBe(true);
		expect(writeText).toHaveBeenCalledWith('x');
		expect(
			await copyText(
				{
					writeText: () => {
						throw new Error('no');
					}
				},
				'x'
			)
		).toBe(false);
	});
});
