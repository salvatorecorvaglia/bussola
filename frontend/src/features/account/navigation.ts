import { useLocation, useNavigate } from "react-router-dom";
import * as api from "../../api/generated.ts";
export const tabs = [
	"transactions",
	"assets",
	"created-assets",
	"created-applications",
] as const;
export type Tab = (typeof tabs)[number];

export function useAccountNavigation() {
	const location = useLocation(),
		navigate = useNavigate();
	const view = location.state?.account;
	const query = new URLSearchParams(location.search);
	const tab =
		tabs.find((value) => value === query.get("tab")) ?? "transactions";
	const type =
		tab !== "transactions"
			? ""
			: (api.filterValues.find((value) => value === query.get("type")) ?? "");
	const pages: string[] =
		view?.tab === tab && view?.type === type && Array.isArray(view?.pages)
			? view.pages
			: [];
	function change(tab: Tab, type: string = "", pages: string[] = []) {
		const query = new URLSearchParams();
		const network = new URLSearchParams(location.search).get("network");
		if (network) query.set("network", network);
		query.set("tab", tab);
		if (type) query.set("type", type);
		navigate(`${location.pathname}?${query}`, {
			replace: true,
			state: { account: { tab, type, pages } },
		});
	}
	return { tab, type, pages, change } as const;
}
