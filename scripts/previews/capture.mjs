import assert from "node:assert/strict";
import { createServer } from "node:http";
import { mkdir, readdir, readFile, stat } from "node:fs/promises";
import {
  dirname,
  extname,
  isAbsolute,
  join,
  normalize,
  relative,
  resolve,
} from "node:path";
import { chromium } from "playwright";

const repository = process.env.PREVIEW_REPOSITORY;
const site = process.env.PREVIEW_SITE;
const browserChannel = (process.env.PREVIEW_BROWSER_CHANNEL || "").trim();
const assertOnly = process.env.PREVIEW_ASSERT_ONLY === "1";
const selectedPlugins = new Set(
  (process.env.PREVIEW_PLUGINS || "")
    .split(/[\s,]+/)
    .map((value) => value.trim())
    .filter(Boolean),
);

if (!repository || !site) {
  throw new Error("Missing preview capture environment.");
}

const contentTypes = new Map([
  [".css", "text/css; charset=utf-8"],
  [".html", "text/html; charset=utf-8"],
  [".ico", "image/x-icon"],
  [".js", "text/javascript; charset=utf-8"],
  [".json", "application/json; charset=utf-8"],
  [".png", "image/png"],
  [".svg", "image/svg+xml"],
  [".woff2", "font/woff2"],
]);

const previewCSS = `
  .topbar,
  .sidebar,
  .sidebar-backdrop,
  .sidebar-visibility-toggle,
  .page-heading,
  .page-contents,
  .contents-backdrop,
  .contents-toggle,
  footer {
    display: none !important;
  }

  .shell,
  main,
  main.with-page-contents,
  article.page,
  .page-reading,
  .page-reading.with-contents {
    display: block !important;
    width: auto !important;
    max-width: none !important;
    min-width: 0 !important;
    margin: 0 !important;
    padding: 0 !important;
  }

  .prose {
    box-sizing: border-box !important;
    width: 820px !important;
    max-width: none !important;
    margin: 0 !important;
    padding: 32px 36px !important;
  }
`;

async function pluginDirectories() {
  const entries = await readdir(repository, { withFileTypes: true });
  const result = [];

  for (const entry of entries) {
    if (!entry.isDirectory()) continue;

    try {
      await stat(join(repository, entry.name, "plugin.yaml"));
      if (selectedPlugins.size === 0 || selectedPlugins.has(entry.name)) {
        result.push(entry.name);
      }
    } catch {
      // Ordinary repository directories are not plugins.
    }
  }

  return result.sort();
}

function safeSitePath(pathname) {
  const decoded = decodeURIComponent(pathname);
  const relativePath = decoded.replace(/^\/+/, "");
  const root = resolve(site);
  let filename = resolve(root, normalize(relativePath));
  const remainder = relative(root, filename);

  if (
    remainder === ".." ||
    remainder.startsWith("../") ||
    remainder.startsWith("..\\") ||
    isAbsolute(remainder)
  ) {
    return "";
  }
  if (decoded.endsWith("/")) {
    filename = join(filename, "index.html");
  }

  return filename;
}

async function responseFile(pathname) {
  let filename = safeSitePath(pathname);
  if (!filename) return null;

  try {
    const info = await stat(filename);
    if (info.isDirectory()) filename = join(filename, "index.html");
  } catch {
    if (!extname(filename)) filename = join(filename, "index.html");
  }

  try {
    return {
      filename,
      data: await readFile(filename),
    };
  } catch {
    return null;
  }
}

const server = createServer(async (request, response) => {
  const url = new URL(request.url || "/", "http://127.0.0.1");
  const file = await responseFile(url.pathname);

  if (!file) {
    response.writeHead(404, { "Content-Type": "text/plain; charset=utf-8" });
    response.end("Not found");
    return;
  }

  response.writeHead(200, {
    "Content-Type":
      contentTypes.get(extname(file.filename).toLowerCase()) ||
      "application/octet-stream",
    "Cache-Control": "no-store",
  });
  response.end(file.data);
});

await new Promise((resolveServer, rejectServer) => {
  server.once("error", rejectServer);
  server.listen(0, "127.0.0.1", resolveServer);
});

const address = server.address();
if (!address || typeof address === "string") {
  await new Promise((resolveServer) => server.close(resolveServer));
  throw new Error("Could not resolve preview server address.");
}
const baseURL = `http://127.0.0.1:${address.port}`;

const launchOptions = { headless: true };
if (browserChannel) launchOptions.channel = browserChannel;

let browser;

async function settle(page) {
  await page.evaluate(() => document.fonts.ready);
  await page.waitForFunction(() =>
    [...document.images].every((image) => image.complete),
  );

  const frames = page.locator("iframe.kumbuka-plugin-frame");
  if ((await frames.count()) > 0) {
    await page.waitForFunction(
      () =>
        [...document.querySelectorAll("iframe.kumbuka-plugin-frame")].every(
          (frame) => frame.dataset.pluginReady === "true",
        ),
      undefined,
      { timeout: 15_000 },
    );
  }

  await page.waitForTimeout(150);
}

async function assertIncludes(page) {
  const breadcrumb = page.locator(".prose .include-breadcrumbs").first();
  await breadcrumb.waitFor({ state: "visible" });

  const text = (await breadcrumb.textContent())?.trim().replace(/\s+/g, " ");
  const expected =
    "Included from · Pages / operations/shared-warning / Warning";

  if (text !== expected) {
    throw new Error(
      `Includes breadcrumb mismatch: got ${JSON.stringify(text)}, want ${JSON.stringify(expected)}.`,
    );
  }

  const warning = page.getByRole("heading", { name: "Warning", level: 2 });
  await warning.waitFor({ state: "visible" });
}

async function assertRunbook(page) {
  const frame = page.frameLocator("iframe.kumbuka-plugin-frame");
  const graph = frame.getByRole("list", { name: "Decision runbook" });
  await graph.waitFor({ state: "visible" });
  assert.equal(await graph.locator(".decision").count(), 3);
  assert.equal(await graph.locator(".end").count(), 2);
  assert.equal(
    await graph.getByText("Contact Marco", { exact: true }).count(),
    1,
  );
  const diagnostic = await graph.evaluate(() => {
    const root = document.createElement("div");
    globalThis.kumbukaPlugin.render(root, {
      source: "start: Start\n  -> missing",
      theme: "dark",
    });
    return [
      root.querySelector("p")?.textContent,
      Boolean(root.querySelector("pre")),
    ];
  });
  assert.deepEqual(diagnostic, [
    'Runbook: Line 2: unknown step "missing".',
    false,
  ]);
}

async function assertOpenAPI(page) {
  const block = page.locator(
    '[data-kumbuka-plugin="me.kumbuka.openapi"][data-kumbuka-module="reference"]',
  );
  assert.equal(
    await block.count(),
    1,
    "OpenAPI postprocessor did not produce exactly one reference block",
  );
  assert.equal(
    await block
      .locator(
        ":scope > [data-kumbuka-fallback] .openapi-source[data-kumbuka-payload]",
      )
      .count(),
    1,
    "OpenAPI renderer payload is missing from generated HTML",
  );
  const catalog = await page.locator("#kumbuka-plugin-modules").textContent();
  assert.ok(
    JSON.parse(catalog || "[]").some(
      (module) =>
        module.plugin_id === "me.kumbuka.openapi" &&
        module.module_id === "reference",
    ),
    "OpenAPI browser module is missing from static site catalog",
  );
  const frames = block.locator("iframe.kumbuka-plugin-frame");
  await frames.first().waitFor({ state: "visible" });
  assert.equal(
    await frames.first().getAttribute("sandbox"),
    "allow-scripts",
    "OpenAPI must retain the opaque sandbox",
  );
  const frame = block.frameLocator("iframe.kumbuka-plugin-frame");
  await frame
    .getByText("Example API", { exact: true })
    .first()
    .waitFor({ state: "visible" });
  await frame
    .getByText("Health check", { exact: true })
    .filter({ visible: true })
    .first()
    .waitFor({ state: "visible" });
  const download = page.getByRole("button", {
    name: "Download original specification",
  });
  await download.waitFor({ state: "visible" });
  const [file] = await Promise.all([
    page.waitForEvent("download"),
    download.click(),
  ]);
  assert.equal(file.suggestedFilename(), "openapi.yaml");
  const contents = await readFile(await file.path(), "utf8");
  assert.match(contents, /openapi: 3\.0\.3/);

  const storage = await frame.locator("html").evaluate(() => {
    localStorage.setItem("openapi-preview", "temporary");
    let parentBlocked = false;
    try {
      void parent.document.body;
    } catch {
      parentBlocked = true;
    }
    return { value: localStorage.getItem("openapi-preview"), parentBlocked };
  });
  assert.deepEqual(storage, { value: "temporary", parentBlocked: true });
  const oldFrame = await frames.first().elementHandle();
  await page.evaluate(() => {
    document.documentElement.style.colorScheme = "dark";
    document.documentElement.dataset.theme = "Dark";
  });
  await page.waitForFunction((old) => !old.isConnected, oldFrame);
  await frame
    .getByText("Example API", { exact: true })
    .first()
    .waitFor({ state: "visible" });
  assert.equal(
    await frame.locator("html").evaluate((node) => node.style.colorScheme),
    "dark",
  );
  assert.equal(
    await frame
      .locator("html")
      .evaluate(() => localStorage.getItem("openapi-preview")),
    null,
    "Storage must not survive remounts",
  );
  await page.evaluate(() => {
    document.documentElement.style.colorScheme = "light";
    document.documentElement.dataset.theme = "Light";
  });
}

async function capturePreview(page, plugin) {
  const openapiErrors = [];
  const openapiRequests = [];
  const onError = (error) => openapiErrors.push(error.message);
  const onConsole = (message) => {
    if (message.type() === "error") openapiErrors.push(message.text());
  };
  const onRequest = (request) => {
    if (
      ["fetch", "xhr", "websocket", "eventsource"].includes(
        request.resourceType(),
      ) ||
      new URL(request.url()).origin !== new URL(baseURL).origin
    )
      openapiRequests.push(request.url());
  };
  if (plugin === "openapi") {
    page.on("pageerror", onError);
    page.on("console", onConsole);
    page.on("request", onRequest);
  }
  const path = `/${plugin}/`;
  const response = await page.goto(new URL(path, baseURL).toString(), {
    waitUntil: "networkidle",
  });
  if (!response || !response.ok()) {
    throw new Error(
      `Preview page ${path} returned HTTP ${response?.status() ?? "unknown"}.`,
    );
  }

  await settle(page);

  if (plugin === "includes") {
    await assertIncludes(page);
  }
  if (plugin === "runbook") await assertRunbook(page);
  if (plugin === "openapi") {
    await assertOpenAPI(page);
    await settle(page);
    assert.deepEqual(
      openapiErrors,
      [],
      "OpenAPI must initialize and change themes without browser errors",
    );
    assert.deepEqual(
      openapiRequests,
      [],
      "OpenAPI must not attempt API, telemetry, or external asset requests",
    );
    page.off("pageerror", onError);
    page.off("console", onConsole);
    page.off("request", onRequest);
  }
  if (assertOnly) return;

  await page.addStyleTag({ content: previewCSS });

  const preview = page.locator(".prose").first();
  await preview.waitFor({ state: "visible" });

  const output = join(repository, plugin, "assets", "preview.png");
  await mkdir(dirname(output), { recursive: true });
  await preview.screenshot({
    path: output,
    animations: "disabled",
  });
}

try {
  browser = await chromium.launch(launchOptions);
  const plugins = await pluginDirectories();
  const context = await browser.newContext({
    viewport: { width: 1280, height: 900 },
    deviceScaleFactor: 1,
    colorScheme: "light",
    reducedMotion: "reduce",
    serviceWorkers: "block",
  });
  const page = await context.newPage();
  page.setDefaultTimeout(15_000);
  page.on("console", (message) => {
    if (["error", "warning"].includes(message.type())) {
      console.error(
        `[browser ${message.type()}] ${message.location().url}: ${message.text()}`,
      );
    }
  });
  page.on("pageerror", (error) => console.error("[browser exception]", error));
  page.on("requestfailed", (request) =>
    console.error(
      `[browser request failed] ${request.url()}: ${request.failure()?.errorText}`,
    ),
  );
  page.on("response", (response) => {
    if (response.status() >= 400)
      console.error(`[browser HTTP ${response.status()}] ${response.url()}`);
  });

  for (const plugin of plugins) {
    await capturePreview(page, plugin);
  }

  await context.close();
  if (assertOnly) {
    console.log(
      `Verified ${plugins.length} plugin browser preview${plugins.length === 1 ? "" : "s"}.`,
    );
  } else {
    console.log(`Generated ${plugins.length} cropped plugin previews.`);
  }
} finally {
  await browser?.close();
  await new Promise((resolveServer) => server.close(resolveServer));
}
