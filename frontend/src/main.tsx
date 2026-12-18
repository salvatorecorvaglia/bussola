import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import logo from "../../resources/bussola.svg?no-inline";
import { App } from "./app/App.tsx";
import "./styles/index.css";

const root = document.getElementById("root");
if (root)
	createRoot(root).render(
		<BrowserRouter>
			<link rel="icon" type="image/svg+xml" href={logo} />
			<App />
		</BrowserRouter>,
	);
