// Facade re-exported for shadcn-svelte components compatibility.
// shadcn generates imports like: import { cn, type WithElementRef } from "#src/utils.js"

export type {
	WithElementRef,
	WithoutChild,
	WithoutChildren,
	WithoutChildrenOrChild
} from 'bits-ui';
export { cn } from 'cn';

export const formatTime = (iso: string) =>
	new Date(iso).toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' });

const TOKEN_UNITS = ['', 'K', 'M', 'B'];

export const formatTokens = (n: number | null): string => {
	if (n === null) return '-';
	let i = 0;
	let v = n;
	while (i < TOKEN_UNITS.length - 1 && Math.round(Math.abs(v) * 10) / 10 >= 1000) {
		v /= 1000;
		i++;
	}
	return `${i === 0 ? v : Number(v.toFixed(1))}${TOKEN_UNITS[i]}`;
};
