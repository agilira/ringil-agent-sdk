import { expect, it } from "vitest";
import { newPage } from "../src/ArtifactTabs";
import type { Artifact } from "../src/types";

const page = (id: string, more: Partial<Artifact> = {}) =>
  ({
    id,
    path: `${id}.html`,
    title: id,
    kind: "html",
    by: "agent",
    state: "present",
    created: `2026-12-28T10:00:0${id}Z`,
    ...more,
  }) as Artifact;

it("is the last page made that nobody looked at", () => {
  expect(newPage([page("1"), page("3", { by: "worker" }), page("2")])?.id).toBe(
    "3",
  );
});
it("is none once looked at, gone, the person's, or no page", () => {
  expect(
    newPage([
      page("1", { opened: "2026-12-28T11:00:00Z" }),
      page("2", { state: "missing" }),
      page("3", { by: "user" }),
      page("4", { kind: "image", path: "4.png" }),
    ]),
  ).toBeUndefined();
});
