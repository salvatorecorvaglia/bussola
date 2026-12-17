import type { ButtonHTMLAttributes, ReactNode } from "react";

export function Button({
	type = "button",
	...props
}: ButtonHTMLAttributes<HTMLButtonElement>) {
	return <button type={type} {...props} />;
}
export function Badge({ children }: { children: ReactNode }) {
	return <span className="badge">{children}</span>;
}
export function Notice({
	children,
	tone = "info",
}: {
	children: ReactNode;
	tone?: "warning" | "error" | "info";
}) {
	return (
		<p
			className={`notice ${tone}`}
			role={tone === "error" ? "alert" : "status"}
		>
			{children}
		</p>
	);
}
export function EmptyState({
	children = "No records available",
}: {
	children?: ReactNode;
}) {
	return (
		<div className="empty-feed" role="status">
			{children}
		</div>
	);
}
