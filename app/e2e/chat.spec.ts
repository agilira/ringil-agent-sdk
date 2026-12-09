import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import { readFileSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { join } from "node:path";
test("real chat streaming, tools, approvals and artifact", async ({ page }) => {
  await signin(page);
  await page.getByRole("button", { name: /^Approval mode:/ }).click();
  await page.getByRole("menuitemradio", { name: /^Manual/ }).click();
  const prompt =
    "Use write_file to create welcome.md in the current working directory containing a short greeting in Markdown. Then call add_artifact with path welcome.md and title Welcome. Call the actual tools; do not just show code.";
  const yes = page.getByRole("button", { name: "Yes", exact: true });
  for (let attempt = 0; attempt < 3; attempt++) {
    await page
      .getByRole("textbox", { name: "Message your agent" })
      .fill(prompt);
    await page.getByRole("button", { name: "Send", exact: true }).click();
    await expect
      .poll(
        async () =>
          (await yes.first().isVisible()) ||
          (await page.locator(".error").count()) > 0,
        { timeout: 180000 },
      )
      .toBeTruthy();
    if (await yes.first().isVisible()) break;
    const error = await page.locator(".error").allTextContents();
    if (
      attempt === 2 ||
      !/429|rate.limit|too many requests/i.test(error.join(" "))
    )
      throw new Error(
        "The real model could not start the acceptance run: " + error.join(" "),
      );
    await page.waitForTimeout(30000);
  }
  // each click waits for its answer to reach the server: a card still on
  // screen while its answer is on the way is disabled, and a second click
  // on it would wait for a button that never comes back
  await Promise.all([
    page.waitForResponse(
      (r) => r.url().includes("/approvals/") && r.request().method() === "POST",
    ),
    yes.first().click(),
  ]);
  const deadline = Date.now() + 180000;
  while (
    Date.now() < deadline &&
    (await page.getByRole("button", { name: "Stop", exact: true }).isVisible())
  ) {
    if (await yes.first().isVisible()) {
      await Promise.all([
        page.waitForResponse(
          (r) =>
            r.url().includes("/approvals/") && r.request().method() === "POST",
        ),
        yes.first().click(),
      ]);
    }
    await page.waitForTimeout(250);
  }
  await expect(
    page.getByRole("button", { name: "Stop", exact: true }),
  ).toBeHidden({ timeout: 180000 });
  // the steps line, opened, names the file written
  await page.locator(".steps-line").last().click();
  await expect(page.locator(".steps-box").last()).toContainText("welcome.md");
  // the panel opens by itself when the file is added; its card reopens it
  const panel = page.locator("aside.artifacts");
  if (!(await panel.isVisible()))
    await page.locator(".artifact-card").first().click();
  await expect(panel).toContainText("welcome.md");
  await expect(panel.getByRole("button", { name: "Open" })).toBeVisible();
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  // its lines picked by keyboard (WCAG 2.1.1): Esc lets them go, the
  // panel stays; Enter hands them to the composer
  await panel.getByRole("button", { name: "Code", exact: true }).click();
  const code = panel.getByRole("group", { name: "Code, welcome.md" });
  await code.focus();
  await page.keyboard.press("ArrowDown");
  await expect(panel.locator(".line.picked")).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(panel.locator(".line.picked")).toHaveCount(0);
  await expect(panel).toBeVisible();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(page.locator(".composer .chip.cite")).toContainText(
    "welcome.md · line 1",
  );
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page.getByRole("button", { name: "Close", exact: true }).click();
});

test("accessible screens, project handoff and automation", async ({ page }) => {
  await signin(page);
  for (const theme of ["Light", "Dark"]) {
    // the theme is in the app's menu, the hamburger at the top left
    await page.getByRole("button", { name: "Menu", exact: true }).click();
    await page.getByRole("menuitem", { name: /^Theme/ }).click();
    await page.getByRole("menuitemradio", { name: theme, exact: true }).click();
    // the sidebar's screens, and Agents at the top (07/12)
    for (const screen of [
      "Projects",
      "Artifacts",
      "Automations",
      "Plugins",
      "Agents",
      "Server",
    ]) {
      await page
        .getByRole("button", { name: screen, exact: true })
        .first()
        .click();
      await expect(
        page.getByRole("heading", { name: screen, exact: true }),
      ).toBeVisible();
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
    }
    // every chat, the sidebar's View all (a few chats here: its address)
    await page.goto("/chats");
    await expect(
      page.getByRole("heading", { name: "Sessions", exact: true }),
    ).toBeVisible();
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
    await page.getByRole("button", { name: "Settings", exact: true }).click();
    for (const tab of [
      "LLM providers",
      "Search providers",
      "Budget",
      "Global system prompt",
      "Chat apps",
      "Composio",
      "Export and import",
      "General",
    ]) {
      await page.getByRole("button", { name: tab, exact: true }).click();
      await expect(
        page.getByRole("heading", { name: tab, exact: true }),
      ).toBeVisible();
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
    }
    await page.getByRole("button", { name: "Back", exact: true }).click();
    // the app's search: in the sidebar, a dialog that reads
    await page
      .locator(".sidebar")
      .getByRole("button", { name: "Search", exact: true })
      .click();
    await expect(page.getByRole("dialog", { name: "Search" })).toBeVisible();
    expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
    await page.keyboard.press("Escape");
    await page.keyboard.press("Tab");
    await expect(page.locator(":focus")).toBeVisible();
  }
  const unique = Date.now().toString(36);
  await page
    .getByRole("button", { name: "Projects", exact: true })
    .first()
    .click();
  await page.getByRole("button", { name: "Add new", exact: true }).click();
  await page
    .getByLabel("Project name", { exact: true })
    .fill("Acceptance " + unique);
  await page
    .getByLabel("Describe the project (optional)", { exact: true })
    .fill("Test the board with a real agent.");
  await page.getByRole("button", { name: "Create", exact: true }).click();
  await page.getByRole("button", { name: "New card", exact: true }).click();
  await page.getByLabel("Title", { exact: true }).fill("Confirm the handoff");
  await page
    .getByLabel("Content", { exact: true })
    .fill("Say hello briefly. Do not call tools.");
  await choose(page, "Agent", "Main agent");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.locator(".card")).toContainText("Confirm the handoff");
  await choose(page.locator(".card"), "Column", "Review");
  // the select only chooses; the button moves (an arrow does not move it)
  await page
    .getByRole("button", { name: "Move: Confirm the handoff", exact: true })
    .click();
  await expect(
    page.getByRole("region", { name: "Review", exact: true }).locator(".card"),
  ).toContainText("Confirm the handoff");
  await page.getByRole("tab", { name: "Timeline", exact: true }).click();
  await expect(page.locator(".timeline")).toContainText("run started", {
    timeout: 30000,
  });
  await page
    .locator(".timeline")
    .getByRole("button", { name: /^Sessions: / })
    .first()
    .click();
  await settle(page);
  await page
    .getByRole("button", { name: "Projects", exact: true })
    .first()
    .click();
  await page
    .getByRole("button", { name: "Acceptance " + unique, exact: true })
    .click();
  await page.getByRole("tab", { name: "Timeline", exact: true }).click();
  await expect(page.locator(".timeline")).toContainText("run ended", {
    timeout: 180000,
  });
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  await page
    .getByRole("button", { name: "Automations", exact: true })
    .first()
    .click();
  await page.getByRole("button", { name: "Add new", exact: true }).click();
  await page.getByLabel("Name", { exact: true }).fill("acceptance-" + unique);
  await page.getByLabel("Schedule", { exact: true }).fill("@yearly");
  await page
    .getByLabel("What should the agent do?", { exact: true })
    .fill("Reply with a brief greeting. Do not call tools.");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  const item = page.locator("section.surface").filter({
    has: page.getByRole("heading", {
      name: "acceptance-" + unique,
      exact: true,
    }),
  });
  await item.getByRole("button", { name: "Run now", exact: true }).click();
  await expect(
    item.getByRole("button", { name: "Last run", exact: true }),
  ).toBeVisible({ timeout: 180000 });
  await item.getByRole("button", { name: "Last run", exact: true }).click();
  await expect(
    page.getByRole("region", { name: "Last run", exact: true }),
  ).toContainText("Completed", { timeout: 180000 });
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
});

async function signin(page: import("@playwright/test").Page) {
  // the app always signs in, on one's own computer too: a session that
  // ended says how to get back in, and no home shows before it
  await page.addInitScript(() => {
    new MutationObserver(() => {
      if (document.body?.textContent?.includes("What shall we work on?"))
        (window as unknown as { sawHome: boolean }).sawHome = true;
    }).observe(document, { childList: true, subtree: true });
  });
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "Your sign-in has expired" }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => (window as unknown as { sawHome?: boolean }).sawHome ?? false,
    ),
  ).toBe(false);
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
  const state = readFileSync(".e2e-state", "utf8");
  const link = spawnSync(join(state, "ringil"), ["serve", "link"], {
    env: {
      ...process.env,
      XDG_CONFIG_HOME: join(state, "config"),
      XDG_DATA_HOME: join(state, "data"),
    },
    encoding: "utf8",
  });
  const signin = (link.stdout + link.stderr).match(
    /\/signin\?code=[a-f0-9]{64}/,
  )?.[0];
  if (!signin) throw new Error("Could not create sign-in link");
  await page.goto(signin);
  await expect(
    page.getByRole("heading", { name: "What shall we work on?" }),
  ).toBeVisible();
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
}

// choose picks an option of one of the app's menus (SelectField): the
// button named "<name>: <current>", then the item.
async function choose(
  scope: import("@playwright/test").Page | import("@playwright/test").Locator,
  name: string,
  option: string,
) {
  await scope
    .getByRole("button", { name: new RegExp(`^${name}: `) })
    .first()
    .click();
  await scope
    .getByRole("menu", { name, exact: true })
    .getByRole("menuitemradio", { name: option })
    .click();
}

async function settle(page: import("@playwright/test").Page) {
  const stop = page.getByRole("button", { name: "Stop", exact: true });
  // Wait for the run snapshot to attach before observing its final state.
  await expect
    .poll(
      async () =>
        (await stop.isVisible()) || (await page.locator(".answer").count()) > 0,
    )
    .toBeTruthy();
  const end = Date.now() + 150000;
  while (Date.now() < end && (await stop.isVisible())) {
    const approval = page
      .getByRole("button", { name: "Yes", exact: true })
      .first();
    if (await approval.isVisible())
      await Promise.all([
        page.waitForResponse(
          (r) =>
            r.url().includes("/approvals/") && r.request().method() === "POST",
        ),
        approval.click(),
      ]);
    await page.waitForTimeout(250);
  }
  await expect(stop).toBeHidden();
}
