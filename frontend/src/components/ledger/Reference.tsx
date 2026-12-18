import { Check, CircleAlert, Copy } from "lucide-react";
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { useNetworkSearch } from "../../app/routes.tsx";
import { Button } from "../../components/ui/Controls.tsx";
export function LedgerReference({ id, to }: { id: string; to?: string }) {
	const search = useNetworkSearch();
	const [msg, set] = useState("");
	useEffect(() => {
		if (msg === "") return;
		const timer = setTimeout(() => set(""), 1400);
		return () => clearTimeout(timer);
	}, [msg]);
	if (!id) return <>—</>;
	const label = id.length > 20 ? `${id.slice(0, 8)}…${id.slice(-6)}` : id;
	return (
		<span className="hash" title={id}>
			{to ? <Link to={to + search}>{label}</Link> : label}
			<Button
				type="button"
				title="Copy"
				aria-label={`Copy ${id}`}
				onClick={async () => {
					try {
						await navigator.clipboard.writeText(id);
						set("Copied");
					} catch {
						set("Copy failed");
					}
				}}
			>
				{msg === "Copied" ? (
					<Check size={16} />
				) : msg ? (
					<CircleAlert size={16} />
				) : (
					<Copy size={15} />
				)}
			</Button>
			<span
				role="status"
				className={msg === "Copy failed" ? "copy-error" : undefined}
			>
				{msg}
			</span>
		</span>
	);
}
