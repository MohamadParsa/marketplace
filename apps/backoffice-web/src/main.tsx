import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./app/app";
import "./styles.css";
import "./design-a.css";
import "./panel-system.css";
import "./workspace-ux.css";
import "./panel-appearance.css";
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
