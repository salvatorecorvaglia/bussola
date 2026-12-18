import { useEffect, useRef, useState } from "react";
import * as api from "../../api/generated.ts";
import { ApiFailure, execute } from "../../api/transport.ts";
import { Button } from "../../components/ui/Controls.tsx";
export function Abi({ args }: { args: string[] }) {
	const [result, set] = useState("");
	const pending = useRef<AbortController | null>(null);
	useEffect(() => () => pending.current?.abort(), []);
	return (
		<form
			onSubmit={async (e) => {
				e.preventDefault();
				pending.current?.abort();
				const ctrl = new AbortController();
				pending.current = ctrl;
				set("Decoding…");
				const signature = new FormData(e.currentTarget).get("signature");
				try {
					const result = await execute(
						api.decodeABI({ body: { signature: String(signature), args } }),
						ctrl.signal,
					);
					if (!ctrl.signal.aborted)
						set(
							[
								result.signature,
								...(result.values ?? []).map(
									(v, i) => `Argument ${i + 1} = ${v}`,
								),
							].join(" · "),
						);
				} catch (e) {
					if (ctrl.signal.aborted) return;
					set(
						e instanceof ApiFailure && e.status === 400
							? "Unsupported signature or argument mismatch"
							: "Decoder unavailable. Try again.",
					);
				}
			}}
		>
			<input
				onChange={() => {
					pending.current?.abort();
					set("");
				}}
				name="signature"
				aria-label="ARC-4 signature"
				placeholder="method(uint64)void"
			/>
			<Button type="submit">Decode</Button>
			<output>{result}</output>
		</form>
	);
}
