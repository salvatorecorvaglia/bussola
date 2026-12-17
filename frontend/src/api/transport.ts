import { type Network, networkValues } from "./generated.ts";

export function networkOf(search: string): Network {
	const name = new URLSearchParams(search).get("network");
	return networkValues.find((value) => value === name) ?? networkValues[0];
}
export function segment(value: string) {
	if (value === "." || value === ".." || !value) return "%00";
	return encodeURIComponent(value);
}
export class ApiFailure extends Error {
	readonly status: number;
	constructor(status: number) {
		const messages: Record<number, string> = {
			400: "Invalid identifier or checksum",
			404: "No matching record",
			429: "Rate limited. Try again shortly.",
			503: "Network not ready",
			504: "Network request timed out",
		};
		super(messages[status] ?? "Network data unavailable");
		this.status = status;
	}
}
export type RequestSpec<T> = { url: string; body?: string; result?: T };
export function request<T>(
	path: string,
	query: Record<string, string | undefined>,
	payload?: unknown,
): RequestSpec<T> {
	const params = new URLSearchParams();
	for (const [key, value] of Object.entries(query))
		if (value !== undefined) params.set(key, value);
	return {
		url: params.size ? `${path}?${params}` : path,
		body: JSON.stringify(payload),
	};
}
export async function execute<T>(
	{ url, body }: RequestSpec<T>,
	signal?: AbortSignal,
): Promise<T> {
	const response = await fetch(url, {
		signal,
		body,
		method: body === undefined ? "GET" : "POST",
		headers: body === undefined ? {} : { "Content-Type": "application/json" },
	});
	if (!response.ok) throw new ApiFailure(response.status);
	return response.json();
}

export type StreamSpec<T> = { streamURL: string; event?: T };
export function streamRequest<T>(
	path: string,
	query: Record<string, string | undefined>,
): StreamSpec<T> {
	return { streamURL: request(path, query).url };
}
