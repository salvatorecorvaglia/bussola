export function amount(v: string, d = 6) {
	if (
		typeof v !== "string" ||
		target(v) !== "number" ||
		!Number.isInteger(d) ||
		d < 0 ||
		d > 19
	)
		return "—";
	const a = BigInt(v)
		.toString()
		.padStart(d + 1, "0");
	return (
		BigInt(a.slice(0, a.length - d)).toLocaleString("en-US") +
		(d ? `.${a.slice(-d)}` : "")
	);
}
export function target(v: string) {
	if (/^\d+$/.test(v) && v.length <= 20 && BigInt(v) <= 18446744073709551615n)
		return "number";
	if (/^[A-Z2-7]{58}$/i.test(v)) return "address";
	if (/^[A-Z2-7]{52}$/i.test(v)) return "tx";
	if (v.length <= 253 && /^[a-z0-9]+([.][a-z0-9]+)*[.]algo$/i.test(v))
		return "nfd";
	return "";
}
export function timestampISO(seconds: string) {
	if (target(seconds) !== "number") return;
	const date = new Date(Number(seconds) * 1000);
	return Number.isFinite(date.getTime()) ? date.toISOString() : undefined;
}
export function utcTime(seconds: string) {
	return timestampISO(seconds)?.split("T")[1].slice(0, 8) ?? "—";
}
