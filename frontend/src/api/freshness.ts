// Each network's dashboard is mounted under its own route key.
export function acceptsRound(previous: bigint | undefined, value: object) {
	if (!("round" in value) || typeof value.round !== "string") return true;
	return previous === undefined || BigInt(value.round) >= previous;
}
