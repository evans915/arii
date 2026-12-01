import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { connectBackend } from "./native";
import "./style.css";

connectBackend();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
