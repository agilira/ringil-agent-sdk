import React from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { Tips } from "./Tips";
import "./style.css";
import "./fonts.css";
import { watchKeys } from "./keys";
watchKeys(document.documentElement);
createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
    <Tips />
  </React.StrictMode>,
);
