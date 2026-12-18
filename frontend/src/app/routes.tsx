import { matchPath, useLocation } from "react-router-dom";
import * as api from "../api/generated.ts";
import { networkQuery } from "../api/transport.ts";
export function useNetworkSearch() {
	const network = new URLSearchParams(useLocation().search).get("network");
	return network ? `?network=${encodeURIComponent(network)}` : "";
}
export const resources = {
	address: (address: string, network: api.Network) =>
		api.account({ address, network }),
	tx: (txid: string, network: api.Network) =>
		api.transaction({ txid, network }),
	app: (id: string, network: api.Network) => api.application({ id, network }),
	asset: (id: string, network: api.Network) => api.asset({ id, network }),
	block: (round: string, network: api.Network) => api.block({ round, network }),
	group: (groupId: string, network: api.Network) =>
		api.group({ groupId, network }),
};
export type Kind = keyof typeof resources;
export function resourcePath(
	kind: Kind,
	id: string | bigint,
	network?: api.Network,
) {
	return `/${kind}/${encodeURIComponent(String(id))}${network ? networkQuery(network) : ""}`;
}
export function isKind(k: string): k is Kind {
	return Object.hasOwn(resources, k);
}

export function route(pathname: string) {
	if (pathname === "/") return { page: "home" } as const;
	const { kind, id } = matchPath("/:kind/:id", pathname)?.params ?? {};
	if (kind && id && isKind(kind)) return { page: "detail", kind, id } as const;
	return { page: "missing" } as const;
}
