import { createContext } from "react";
export const LocalNFD = createContext(false);
export function preference(key: string, value?: string) {
	try {
		if (value !== undefined) localStorage.setItem(key, value);
		return localStorage.getItem(key);
	} catch {
		return null;
	}
}
