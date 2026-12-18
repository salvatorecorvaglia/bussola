import type { Network } from "./generated.ts";
export function networkQuery(network: Network) {
	return `?network=${network}`;
}
export function segment(value: string) {
	if (value === "." || value === ".." || !value) return "%00";
	return encodeURIComponent(value);
}
function validationMessage(url: string) {
	const path = url.split("?")[0];
	if (path.includes("/abi/"))
		return "Check the ARC-4 signature and encoded arguments";
	if (path.includes("/dashboard") || path.endsWith("/ready"))
		return "Invalid network or dashboard options";
	if (/accounts\/[^/?]+\//.test(path))
		return "Invalid account, transaction filter or page token";
	if (path.includes("/blocks/")) return "Invalid block round";
	if (path.includes("/assets/") || path.includes("/applications/"))
		return "Invalid resource number";
	if (path.includes("/nfd/")) return "Invalid Algorand name";
	return "Invalid identifier or checksum";
}
export class ApiFailure extends Error {
	readonly status: number;
	constructor(status: number, url = "") {
		const messages: Record<number, string> = {
			400: validationMessage(url),
			404: "No matching record",
			429: "Rate limited. Try again shortly.",
			503: "Network not ready",
			504: "Network request timed out",
		};
		super(messages[status] ?? "Network data unavailable");
		this.status = status;
	}
}
export type RequestSpec<T> = {
	url: string;
	validate: (value: unknown) => value is T;
	body?: string;
	result?: T;
};
export function request<T>(
	path: string,
	query: Record<string, string | undefined>,
	validate: (value: unknown) => value is T,
	payload?: unknown,
): RequestSpec<T> {
	const params = new URLSearchParams();
	for (const [key, value] of Object.entries(query))
		if (value !== undefined) params.set(key, value);
	return {
		validate,
		url: params.size ? `${path}?${params}` : path,
		body: JSON.stringify(payload),
	};
}
export async function execute<T>(
	{ url, body, validate }: RequestSpec<T>,
	signal?: AbortSignal,
): Promise<T> {
	const response = await fetch(url, {
		signal,
		body,
		method: body === undefined ? "GET" : "POST",
		headers: body === undefined ? {} : { "Content-Type": "application/json" },
	});
	if (!response.ok) throw new ApiFailure(response.status, url);
	const value: unknown = await response.json();
	if (!validate(value)) throw new ApiFailure(502);
	return value;
}

export type StreamSpec<T> = {
	streamURL: string;
	validate: (value: unknown) => value is T;
	event?: T;
};
export function streamRequest<T>(
	path: string,
	query: Record<string, string | undefined>,
	validate: (value: unknown) => value is T,
): StreamSpec<T> {
	return { validate, streamURL: request(path, query, validate).url };
}
