import React from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { Tips } from "./Tips";
import "./style.css";
import "./fonts.css";
import { watchKeys } from "./keys";
import { landed } from "./place";
watchKeys(document.documentElement);
void landed().finally(() =>
  createRoot(document.getElementById("root")!).render(
    <React.StrictMode>
      <App />
      <Tips />
    </React.StrictMode>,
  ),
);
