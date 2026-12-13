export interface Clipboard {
	writeText: (text: string) => Promise<void>;
}

export const browserClipboard: Clipboard = {
	writeText: (text) => navigator.clipboard.writeText(text)
};

// Resolves false instead of throwing, also when writeText throws synchronously.
export const copyText = (clipboard: Clipboard, text: string): Promise<boolean> =>
	Promise.resolve()
		.then(() => clipboard.writeText(text))
		.then(() => true)
		.catch(() => false);

// Anthropic-style clients append /v1 themselves, so that URL is the bare origin.
export const baseUrls = (origin: string) => ({
	openai: `${origin}/v1`,
	anthropic: origin
});

export const curlExample = (origin: string, key = '<proxy-key>', model = '<virtual-model>') =>
	`curl ${origin}/v1/chat/completions \\
  -H "Authorization: Bearer ${key}" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"${model}","messages":[{"role":"user","content":"hi"}]}'`;
