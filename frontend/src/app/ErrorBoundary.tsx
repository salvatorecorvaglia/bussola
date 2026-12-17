import { Component, type ReactNode } from "react";
export class ErrorBoundary extends Component<{ children: ReactNode }> {
	state = { failed: false };
	static getDerivedStateFromError() {
		return { failed: true };
	}
	render() {
		return this.state.failed ? (
			<section role="alert">
				This record could not be displayed.{" "}
				<button type="button" onClick={() => window.location.reload()}>
					Reload
				</button>{" "}
				<a href={`/${window.location.search}`}>Home</a>
			</section>
		) : (
			this.props.children
		);
	}
}
