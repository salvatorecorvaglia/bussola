import { type FormEvent, useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { type Network, resolve } from "../../api/generated.ts";
import { ApiFailure, execute } from "../../api/transport.ts";
import { resourcePath } from "../../app/routes.tsx";

import { target } from "../../utils/format.ts";
export function useSearch(network: Network) {
	const pending = useRef<AbortController | null>(null);
	const [resolving, setResolving] = useState(false);
	const first = useRef<HTMLAnchorElement>(null);
	const input = useRef<HTMLInputElement>(null),
		[query, setQuery] = useState(""),
		[error, setError] = useState(""),
		go = useNavigate();
	useEffect(() => {
		function key(e: KeyboardEvent) {
			if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
				e.preventDefault();
				input.current?.focus();
			}
		}
		document.addEventListener("keydown", key);
		return () => {
			pending.current?.abort();
			document.removeEventListener("keydown", key);
		};
	}, []);
	const id = query.trim(),
		kind = target(id);
	const submit = async (e: FormEvent<HTMLFormElement>) => {
		e.preventDefault();
		if (!kind)
			return setError(
				"Enter an Algorand address, transaction ID, number or .algo name",
			);
		if (kind === "number") return first.current?.focus();
		if (kind === "nfd") {
			pending.current?.abort();
			const ctrl = new AbortController();
			pending.current = ctrl;
			setResolving(true);
			setError("");
			try {
				const a = await execute(
					resolve({ name: id.toLowerCase(), network }),
					ctrl.signal,
				);
				if (!ctrl.signal.aborted)
					go(resourcePath("address", a.address, network));
			} catch (error) {
				if (!ctrl.signal.aborted)
					setError(
						error instanceof ApiFailure
							? error.status === 404
								? "Name not found on this network"
								: error.message
							: "Name service unavailable. Try again.",
					);
			} finally {
				if (!ctrl.signal.aborted) setResolving(false);
			}
		} else go(resourcePath(kind, id.toUpperCase(), network));
	};
	function change(value: string) {
		pending.current?.abort();
		setResolving(false);
		setQuery(value);
		setError("");
	}
	return { id, kind, query, first, input, error, resolving, change, submit };
}
