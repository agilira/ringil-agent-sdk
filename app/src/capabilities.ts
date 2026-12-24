// capabilities.ts: what Ringil can do, as Ringil knows it (TASK-42): what
// the Canvas makes and the apps of Creative, from the lists the app offers
// them with, and what the app does for anyone. Never the models nor their
// tools (24/12, Antonio: the package is the same for all).
// tests/capabilities.test.ts writes it to cmd/ringil/capabilities.json,
// which the program holds.

import { creates, creativeApps, type Create } from "./create";

const forAnyone = [
  "copywriting",
  "images",
  "web research",
  "data analysis",
  "automations",
  "projects",
];

const made = ({ kind, does }: Create) => ({ kind, does });

export const capabilities = () => ({
  canvas: creates.map(made),
  creative: creativeApps.map(made),
  app: forAnyone,
});
